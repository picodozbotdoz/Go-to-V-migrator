// Package base asserts channels to anonymous interfaces; the implementers
// live in a package it cannot import.
package base

type Channel interface{ Name() string }

type Recorder interface{ Record(s string) }

type Base struct {
	owner Channel
	rec   Recorder
}

func (b *Base) SetOwner(ch Channel)     { b.owner = ch }
func (b *Base) SetRecorder(r Recorder) { b.rec = r }
func (b *Base) Fire(msg string) {
	if b.owner != nil && b.rec != nil {
		b.rec.Record(b.owner.Name() + ": " + msg)
	}
}

type Log struct{ Lines []string }

func (l *Log) Record(s string) { l.Lines = append(l.Lines, s) }

// Wire injects the recorder and owner through anonymous interfaces.
func Wire(ch Channel, l *Log) {
	if s, ok := ch.(interface{ SetRecorder(r Recorder) }); ok {
		s.SetRecorder(l)
	}
	if s, ok := ch.(interface{ SetOwner(ch Channel) }); ok {
		s.SetOwner(ch)
	}
	if _, ok := ch.(interface{ Missing() }); !ok {
		l.Record("no Missing on " + ch.Name())
	}
}
