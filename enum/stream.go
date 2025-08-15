package enum

type StreamMessageType string

const (
	Ping     StreamMessageType = "ping"
	Generate StreamMessageType = "generate"
)

func (x StreamMessageType) String() string {
	return string(x)
}

type StreamStatus int

const (
	Idle StreamStatus = iota
	StillAlive
	CommandSuccess
	CommandFailed
	DoneGenerating
	Busy
)

func (x StreamStatus) String() string {
	return [...]string{"Idle", "StillAlive", "CommandSuccess", "CommandFailed", "DoneGenerating", "Busy"}[x]
}

func StatusFromInt(status int32) string {
	return [...]string{"Idle", "StillAlive", "CommandSuccess", "CommandFailed", "DoneGenerating", "Busy"}[status]
}

func (x StreamStatus) Int() int32 {
	return int32(x)
}
