// Package sched : tâches et canaux de Zix (spawn, channel, send, recv, close,
// yield), partagés par l'interpréteur, la VM et le runtime Go.
//
// L'ordonnancement est COOPÉRATIF et déterministe : une seule tâche s'exécute
// à la fois ; elle ne cède la main qu'en se bloquant sur un canal ou par
// yield(). Les tâches prêtes attendent dans une file (FIFO). Chaque tâche est
// une goroutine qui attend son tour (« bâton ») : le résultat est le même à
// chaque exécution et sur chaque moteur (le runtime C suit les mêmes règles).
//
// Règles :
//   - spawn ajoute la tâche en fin de file ; l'appelant continue ;
//   - send donne la valeur au premier receveur en attente (réveillé : fin de
//     file), sinon la met dans le tampon s'il reste de la place, sinon bloque ;
//   - recv prend la tête du tampon (et y fait entrer le premier émetteur en
//     attente, réveillé), sinon la valeur du premier émetteur en attente,
//     sinon null si le canal est fermé, sinon bloque ;
//   - close réveille les receveurs (null) et les émetteurs (erreur) ;
//   - quand main se termine, le programme s'arrête (comme Go) ;
//   - si plus aucune tâche n'est prête, main reçoit l'erreur de blocage.
package sched

import (
	"errors"

	"hafizbkrcompiler/object"
)

// ErrDeadlock : toutes les tâches sont bloquées.
var ErrDeadlock = errors.New("deadlock: all tasks are blocked")

// Failure : erreur non rattrapée dans une tâche, transmise à main.
type Failure struct{ Msg string }

func (f Failure) Error() string { return "task error: " + f.Msg }

// Hook : état propre à chaque tâche d'un moteur (ligne courante, pile...).
type Hook struct {
	Save    func() any
	Restore func(any)
	Init    func() // état initial d'une nouvelle tâche
}

var hooks []Hook

// Register déclare l'état d'un moteur à sauver / restaurer à chaque changement.
func Register(h Hook) { hooks = append(hooks, h) }

type task struct {
	wake  chan error
	state []any
}

var (
	cur, main *task
	runq      []*task
)

func init() { Reset() }

// Reset : nouveau programme, seule la tâche main existe.
func Reset() {
	main = &task{wake: make(chan error, 1)}
	cur = main
	runq = nil
}

func save(t *task) {
	t.state = t.state[:0]
	for _, h := range hooks {
		t.state = append(t.state, h.Save())
	}
}

func restore(t *task) {
	for k, h := range hooks {
		if k < len(t.state) {
			h.Restore(t.state[k])
		}
	}
}

// switchFrom : la tâche courante t s'arrête (bloquée ou yield) ; la suivante
// de la file s'exécute, t attend d'être réveillée.
func switchFrom(t *task) error {
	if len(runq) == 0 {
		return ErrDeadlock
	}
	next := runq[0]
	runq = runq[1:]
	if next == t {
		return nil
	}
	save(t)
	cur = next
	next.wake <- nil
	err := <-t.wake
	cur = t
	restore(t)
	return err
}

// Spawn crée une tâche qui exécutera run (en fin de file).
func Spawn(run func() error) {
	t := &task{wake: make(chan error, 1)}
	runq = append(runq, t)
	go func() {
		<-t.wake
		for _, h := range hooks {
			if h.Init != nil {
				h.Init()
			}
		}
		finish(run())
	}()
}

// finish : la tâche courante est terminée (err : erreur non rattrapée).
func finish(err error) {
	if err != nil { // le programme échoue : main reçoit l'erreur
		for k, t := range runq {
			if t == main {
				runq = append(runq[:k], runq[k+1:]...)
				break
			}
		}
		cur = main
		main.wake <- err
		return
	}
	if len(runq) == 0 { // personne n'est prêt : main est forcément bloqué
		cur = main
		main.wake <- ErrDeadlock
		return
	}
	next := runq[0]
	runq = runq[1:]
	cur = next
	next.wake <- nil
}

// Yield cède la main aux tâches prêtes.
func Yield() error {
	runq = append(runq, cur)
	return switchFrom(cur)
}

// Chan : un canal (capacité 0 = rendez-vous).
type Chan struct {
	Cap    int
	buf    []object.Object
	closed bool
	recvq  []*waiter
	sendq  []*waiter
}

type waiter struct {
	t      *task
	val    object.Object
	closed bool
}

func (*Chan) Type() object.Type  { return "CHANNEL" }
func (*Chan) Inspect() string    { return "chan" }
func NewChan(capacity int) *Chan { return &Chan{Cap: capacity} }

// Send envoie v sur c.
func Send(c *Chan, v object.Object) error {
	if c.closed {
		return errors.New("send on closed channel")
	}
	if len(c.recvq) > 0 {
		w := c.recvq[0]
		c.recvq = c.recvq[1:]
		w.val = v
		runq = append(runq, w.t)
		return nil
	}
	if len(c.buf) < c.Cap {
		c.buf = append(c.buf, v)
		return nil
	}
	w := &waiter{t: cur, val: v}
	c.sendq = append(c.sendq, w)
	if err := switchFrom(cur); err != nil {
		return err
	}
	if w.closed {
		return errors.New("send on closed channel")
	}
	return nil
}

// Recv reçoit une valeur de c (nil : canal fermé et vide).
func Recv(c *Chan) (object.Object, error) {
	if len(c.buf) > 0 {
		v := c.buf[0]
		c.buf = c.buf[1:]
		if len(c.sendq) > 0 {
			w := c.sendq[0]
			c.sendq = c.sendq[1:]
			c.buf = append(c.buf, w.val)
			runq = append(runq, w.t)
		}
		return v, nil
	}
	if len(c.sendq) > 0 {
		w := c.sendq[0]
		c.sendq = c.sendq[1:]
		runq = append(runq, w.t)
		return w.val, nil
	}
	if c.closed {
		return nil, nil
	}
	w := &waiter{t: cur}
	c.recvq = append(c.recvq, w)
	if err := switchFrom(cur); err != nil {
		return nil, err
	}
	return w.val, nil
}

// Close ferme c.
func Close(c *Chan) error {
	if c.closed {
		return errors.New("close of closed channel")
	}
	c.closed = true
	for _, w := range c.recvq {
		runq = append(runq, w.t)
	}
	c.recvq = nil
	for _, w := range c.sendq {
		w.closed = true
		runq = append(runq, w.t)
	}
	c.sendq = nil
	return nil
}
