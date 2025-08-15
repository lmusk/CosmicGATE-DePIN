package model

type SolTransaction struct {
	Slot int `json:"Slot"`
	Meta struct {
		Err               interface{}   `json:"Err"`
		Fee               int           `json:"Fee"`
		PreBalances       []int64       `json:"PreBalances"`
		PostBalances      []int64       `json:"PostBalances"`
		PreTokenBalances  []interface{} `json:"PreTokenBalances"`
		PostTokenBalances []interface{} `json:"PostTokenBalances"`
		LogMessages       []string      `json:"LogMessages"`
		InnerInstructions []struct {
			Index        int `json:"Index"`
			Instructions []struct {
				ProgramIDIndex int    `json:"ProgramIDIndex"`
				Accounts       []int  `json:"Accounts"`
				Data           string `json:"Data"`
			} `json:"Instructions"`
		} `json:"InnerInstructions"`
		LoadedAddresses struct {
			Writable []interface{} `json:"writable"`
			Readonly []interface{} `json:"readonly"`
		} `json:"LoadedAddresses"`
		ReturnData           interface{} `json:"ReturnData"`
		ComputeUnitsConsumed int         `json:"ComputeUnitsConsumed"`
	} `json:"Meta"`
	Transaction struct {
		Signatures []string `json:"Signatures"`
		Message    struct {
			Version string `json:"Version"`
			Header  struct {
				NumRequireSignatures        int `json:"NumRequireSignatures"`
				NumReadonlySignedAccounts   int `json:"NumReadonlySignedAccounts"`
				NumReadonlyUnsignedAccounts int `json:"NumReadonlyUnsignedAccounts"`
			} `json:"Header"`
			Accounts        []string `json:"Accounts"`
			RecentBlockHash string   `json:"RecentBlockHash"`
			Instructions    []struct {
				ProgramIDIndex int    `json:"ProgramIDIndex"`
				Accounts       []int  `json:"Accounts"`
				Data           string `json:"Data"`
			} `json:"Instructions"`
			AddressLookupTables []interface{} `json:"AddressLookupTables"`
		} `json:"Message"`
	} `json:"Transaction"`
	BlockTime   int      `json:"BlockTime"`
	AccountKeys []string `json:"AccountKeys"`
}
