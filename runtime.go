package arce

import (
	lisette "github.com/ivov/lisette/prelude"
	"github.com/ricardocasares/arce/cmd"
)

type Runtime[Model any, Msg any] struct {
	app     App[Model, Msg]
	model   Model
	nextSeq int
	waiting []lisette.Tuple2[int, func(string) lisette.Option[Msg]]
	issued  []lisette.Tuple2[int, cmd.Effect]
}

// Effects waiting for a result, with their sequence numbers.
// Effects issued since the last `take_issued`, in order.
func startRuntime[Model any, Msg any](app App[Model, Msg], url Url) Runtime[Model, Msg] {
	first := app.init(url)
	model := first.model
	command := first.cmd
	rt := Runtime[Model, Msg]{
		app:     app,
		model:   model,
		nextSeq: 0,
		waiting: []lisette.Tuple2[int, func(string) lisette.Option[Msg]]{},
		issued:  []lisette.Tuple2[int, cmd.Effect]{},
	}
	for _, msg := range rt.collect(command) {
		rt.dispatch(msg)
	}
	return rt
}

// Runs `msg` through `update`, then any messages its commands dispatch,
// breadth first.
func (r *Runtime[Model, Msg]) dispatch(msg Msg) {
	pending := []Msg{msg}
	i := 0
	for i < len(pending) {
		step := r.app.update(pending[i], r.model)
		r.model = step.model
		pending = append(pending, r.collect(step.cmd)...)
		i++
	}
}

// Numbers and registers the effects in `command`, and returns the
// messages it dispatches.
func (r *Runtime[Model, Msg]) collect(command cmd.Cmd[Msg]) []Msg {
	if command.Tag == cmd.CmdNone {
		return []Msg{}
	}
	if command.Tag == cmd.CmdPerform {
		effect := command.Perform0
		decode := command.Perform1
		if effect.Kind == "msg" {
			return lisette.OptionMapOr(decode(""), []Msg{}, func(msg Msg) []Msg {
				return []Msg{msg}
			})
		}
		seq := r.nextSeq
		r.nextSeq++
		r.waiting = append(r.waiting, lisette.MakeTuple2[int, func(string) lisette.Option[Msg]](seq, decode))
		r.issued = append(r.issued, lisette.MakeTuple2[int, cmd.Effect](seq, effect))
		return []Msg{}
	}
	cmds := command.Batch
	out := []Msg{}
	for _, c := range cmds {
		out = append(out, r.collect(c)...)
	}
	return out
}

// Delivers the result of effect `seq`. Unknown or settled effects are
// ignored, so a late duplicate cannot run `update` twice.
func (r *Runtime[Model, Msg]) resolve(seq int, payload string) {
	var entry lisette.Tuple2[int, func(string) lisette.Option[Msg]]
	found := false
	for _, entry2 := range r.waiting {
		if entry2.First == seq {
			entry = entry2
			found = true
			break
		}
	}
	if !found {
		return
	}
	r.forget(seq)
	subject := entry.Second(payload)
	if subject.Tag == lisette.OptionSome {
		r.dispatch(subject.SomeVal)
	}
}

// Drops the decoder of effect `seq`.
func (r *Runtime[Model, Msg]) forget(seq int) {
	ref := r
	var result []lisette.Tuple2[int, func(string) lisette.Option[Msg]]
	for _, entry := range r.waiting {
		if entry.First != seq {
			result = append(result, entry)
		}
	}
	ref.waiting = result
}

// Returns the effects issued since the last call, and clears the list.
func (r *Runtime[Model, Msg]) takeIssued() []lisette.Tuple2[int, cmd.Effect] {
	out := r.issued
	r.issued = []lisette.Tuple2[int, cmd.Effect]{}
	return out
}
