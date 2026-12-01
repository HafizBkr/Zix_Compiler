// zixrun.js — exécute le binaire zix (WebAssembly) avec un système de fichiers
// en mémoire : le programme est /play/main.zix, input() lit `stdin`, la sortie
// est transmise au fur et à mesure, read_file / write_file restent en mémoire.
// Utilisé par le Web Worker du playground et par le test Node (test.js).
"use strict";

(function (root) {
	const enc = new TextEncoder();

	function makeErr(code) {
		const e = new Error(code);
		e.code = code;
		return e;
	}

	// Crée le système de fichiers attendu par le runtime Go (syscall/fs_js.go).
	// askInput (facultatif) : () => Promise<texte | null>, appelé quand le
	// programme lit l'entrée et qu'il n'y a plus rien à lire (null = fin).
	function makeFS(files, stdin, onOut, askInput) {
		const data = new Map(); // chemin -> Uint8Array
		for (const [p, text] of Object.entries(files)) data.set(p, enc.encode(text));
		const dirs = new Set(["/", "/play"]);
		let input = enc.encode(stdin || "");
		let inPos = 0;
		const fds = new Map(); // fd -> {path, pos, write}
		let nextFd = 10;
		const decoders = { 1: new TextDecoder(), 2: new TextDecoder() };

		const stat = (path) => {
			const isDir = dirs.has(path);
			if (!isDir && !data.has(path)) return null;
			const size = isDir ? 0 : data.get(path).length;
			return {
				dev: 1, ino: 1, mode: isDir ? 0o40755 : 0o100644, nlink: 1, uid: 0, gid: 0,
				rdev: 0, size, blksize: 4096, blocks: Math.ceil(size / 512),
				atimeMs: 0, mtimeMs: 0, ctimeMs: 0, isDirectory: () => isDir,
			};
		};
		const norm = (p) => (p.startsWith("/") ? p : "/play/" + p).replace(/\/\.\//g, "/");
		const enosys = (...args) => args[args.length - 1](makeErr("ENOSYS"));

		const fs = {
			constants: { O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_TRUNC: 512, O_APPEND: 1024, O_EXCL: 128 },
			writeSync(fd, buf) {
				if (fd === 1 || fd === 2) {
					onOut(fd, decoders[fd].decode(buf, { stream: true }));
					return buf.length;
				}
				const f = fds.get(fd);
				if (!f || !f.write) throw makeErr("EBADF");
				const old = data.get(f.path);
				const n = new Uint8Array(old.length + buf.length);
				n.set(old);
				n.set(buf, old.length);
				data.set(f.path, n);
				return buf.length;
			},
			write(fd, buf, offset, length, position, cb) {
				try {
					cb(null, fs.writeSync(fd, buf.subarray(offset, offset + length)));
				} catch (e) {
					cb(e);
				}
			},
			read(fd, buf, offset, length, position, cb) {
				if (fd === 0) {
					const serve = () => {
						const n = Math.min(length, input.length - inPos);
						buf.set(input.subarray(inPos, inPos + n), offset);
						inPos += n;
						cb(null, n);
					};
					if (inPos < input.length || !askInput) return serve();
					// Entrée épuisée : on demande une ligne, le programme attend.
					askInput().then((text) => {
						if (text != null) {
							const add = enc.encode(text);
							const rest = input.subarray(inPos);
							input = new Uint8Array(rest.length + add.length);
							input.set(rest);
							input.set(add, rest.length);
							inPos = 0;
						}
						serve();
					});
					return;
				}
				const f = fds.get(fd);
				if (!f) return cb(makeErr("EBADF"));
				const src = data.get(f.path);
				const at = position == null ? f.pos : position;
				const n = Math.max(0, Math.min(length, src.length - at));
				buf.set(src.subarray(at, at + n), offset);
				if (position == null) f.pos += n;
				cb(null, n);
			},
			open(path, flags, mode, cb) {
				path = norm(path);
				const write = (flags & 3) !== 0;
				if (!data.has(path) && !dirs.has(path)) {
					if (!(flags & 64)) return cb(makeErr("ENOENT"));
					data.set(path, new Uint8Array(0));
				}
				if (write && (flags & 512)) data.set(path, new Uint8Array(0));
				const fd = nextFd++;
				fds.set(fd, { path, pos: 0, write });
				cb(null, fd);
			},
			close(fd, cb) {
				fds.delete(fd);
				cb(null);
			},
			fstat(fd, cb) {
				if (fd <= 2) return cb(null, { ...stat("/"), mode: 0o20666, isDirectory: () => false });
				const f = fds.get(fd);
				const s = f && stat(f.path);
				s ? cb(null, s) : cb(makeErr("EBADF"));
			},
			stat(path, cb) {
				const s = stat(norm(path));
				s ? cb(null, s) : cb(makeErr("ENOENT"));
			},
			lstat(path, cb) {
				fs.stat(path, cb);
			},
			readdir(path, cb) {
				path = norm(path).replace(/\/$/, "") + "/";
				const names = new Set();
				for (const p of [...data.keys(), ...dirs]) {
					if (p.startsWith(path) && p.length > path.length) names.add(p.slice(path.length).split("/")[0]);
				}
				cb(null, [...names]);
			},
			mkdir(path, perm, cb) {
				dirs.add(norm(path));
				cb(null);
			},
			unlink(path, cb) {
				data.delete(norm(path)) ? cb(null) : cb(makeErr("ENOENT"));
			},
			rmdir(path, cb) {
				dirs.delete(norm(path));
				cb(null);
			},
			fsync(fd, cb) {
				cb(null);
			},
			chmod: enosys, chown: enosys, fchmod: enosys, fchown: enosys, lchown: enosys,
			ftruncate: enosys, link: enosys, readlink: enosys, rename: enosys,
			symlink: enosys, truncate: enosys, utimes: enosys,
		};
		return fs;
	}

	// runZix(module, args, {files, stdin}, onOut) -> Promise<code de sortie>.
	// args : options de zix sans le nom du fichier (ex. ["-vm"]).
	async function runZix(module, args, opts, onOut) {
		const files = Object.assign({ "/play/main.zix": "" }, opts.files || {});
		globalThis.fs = makeFS(files, opts.stdin, onOut, opts.askInput);
		if (globalThis.process && typeof globalThis.process.cwd === "function") {
			try { globalThis.process.cwd = () => "/play"; } catch (e) { /* Node : lecture seule */ }
		}
		const go = new Go();
		go.argv = ["zix", ...args, "/play/main.zix"];
		go.env = { HOME: "/play", ZIX_PLAYGROUND: "1" };
		let code = 0;
		go.exit = (c) => { code = c; };
		const inst = await WebAssembly.instantiate(module, go.importObject);
		await go.run(inst);
		return code;
	}

	root.runZix = runZix;
})(typeof self !== "undefined" ? self : globalThis);
