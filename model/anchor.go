package model

type RegisterNode struct {
	Creator [32]byte
	Node    [32]byte
	NFTSeed [32]byte
	NodeID  uint64
	GPU     uint64
	RAM     uint64
	VRAM    uint64
	Os      uint8
	Arch    uint8
}
