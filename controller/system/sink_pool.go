package system

import shared "github.com/protoxon/sls/internal/system"

type SinkName = shared.SinkName

const (
	LogSink     = shared.LogSink
	InstallSink = shared.InstallSink
)

type SinkPool = shared.SinkPool

func NewSinkPool() *SinkPool { return shared.NewSinkPool() }
