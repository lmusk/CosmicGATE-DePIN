package sol

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	_ "encoding/hex"
	"fmt"
	"log"
	"os"
	"os/signal"
	db2 "p2pGenerate/db"
	"p2pGenerate/model"
	"p2pGenerate/utils"
	"strings"
	"syscall"

	"github.com/blocto/solana-go-sdk/client"
	"github.com/blocto/solana-go-sdk/common"
	rpc2 "github.com/blocto/solana-go-sdk/rpc"
	"github.com/near/borsh-go"

	"github.com/goccy/go-json"

	"github.com/gagliardetto/solana-go"
	"github.com/gagliardetto/solana-go/rpc"
	"github.com/gagliardetto/solana-go/rpc/ws"
)

// ─────────────────────────── constants ────────────────────────────
const (
	DevnetWsUrl  = "wss://devnet.helius-rpc.com/?api-key=0ecdddee-d2c9-418f-9e2a-a8cc309e660d"
	ProgramIdStr = "4HT4D74NjcEAdM6qbCEkmFmec2qZyVEG4njfv5oavzje"
)

var (
	RegisterNodeDisc = utils.AnchorDiscriminator("register_node")
	AddTaskDisc      = utils.AnchorDiscriminator("add_task")
)

var ProgramId = common.PublicKeyFromString(ProgramIdStr)
var ProgramIDSub = solana.MustPublicKeyFromBase58(ProgramIdStr)

// StartSolSub ─────────────────────────  ──────────────────────────────
func StartSolSub() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	wsCli, sub, err := setupWebSocketConnection(ctx)
	if err != nil {
		log.Fatalf("failed to setup websocket connection: %v", err)
	}
	defer wsCli.Close()
	defer sub.Unsubscribe()

	sigC := setupSignalHandler()
	log.Println("📡  listening for NodeRegisterEvent…")

mainLoop:
	for {
		select {
		case sig := <-sigC:
			log.Printf("signal %v – shutting down", sig)
			cancel()

			break mainLoop
		case resp := <-sub.Response():
			if err := processLogResponse(resp); err != nil {
				log.Printf("error processing response: %v", err)
			}
		}
	}
	log.Println("✅  NodeRegisterEvent listener stopped")
}

func setupWebSocketConnection(ctx context.Context) (*ws.Client, *ws.LogSubscription, error) {
	wsCli, err := ws.Connect(ctx, DevnetWsUrl)
	if err != nil {

		return nil, nil, fmt.Errorf("ws connect: %w", err)
	}

	sub, err := wsCli.LogsSubscribeMentions(
		ProgramIDSub,
		rpc.CommitmentConfirmed,
	)
	if err != nil {
		wsCli.Close()

		return nil, nil, fmt.Errorf("subscription failed: %w", err)
	}

	return wsCli, sub, nil
}

func setupSignalHandler() chan os.Signal {
	sigC := make(chan os.Signal, 1)
	signal.Notify(sigC, syscall.SIGINT, syscall.SIGTERM)

	return sigC
}

func processLogResponse(resp *ws.LogResult) error {
	if resp.Value.Signature.IsZero() {
		log.Println("❗️ empty response, skipping")

		return nil
	}

	txResp, err := fetchAndParseTransaction(resp.Value.Signature)
	if err != nil {

		return fmt.Errorf("failed to fetch transaction: %w", err)
	}

	contractIdx := findContractIndex(txResp)
	if contractIdx == -1 {
		log.Printf("contract %s not found in account keys", ProgramId.String())

		return nil
	}

	instructionData, err := extractInstructionData(txResp, contractIdx)
	if err != nil {
		return fmt.Errorf("failed to extract instruction data: %w", err)
	}

	return handleInstruction(instructionData)
}

func fetchAndParseTransaction(sig solana.Signature) (*model.SolTransaction, error) {
	tx, err := Client.Client.GetTransactionWithConfig(
		context.TODO(),
		sig.String(),
		client.GetTransactionConfig{
			Commitment: rpc2.CommitmentConfirmed,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("get tx %s: %w", sig, err)
	}

	t, err := json.Marshal(tx)
	if err != nil {
		return nil, fmt.Errorf("marshal tx %s: %w", sig, err)
	}

	var txResp model.SolTransaction
	if err := json.Unmarshal(t, &txResp); err != nil {
		return nil, fmt.Errorf("unmarshal tx %s: %w", sig, err)
	}

	return &txResp, nil
}

func findContractIndex(txResp *model.SolTransaction) int {
	for i, key := range txResp.Transaction.Message.Accounts {
		if key == ProgramIdStr {
			fmt.Printf("contract %s found at index %d\n", ProgramId.String(), i)

			return i
		}
	}

	return -1
}

type instructionData struct {
	discriminator []byte
	payload       []byte
}

func extractInstructionData(txResp *model.SolTransaction, contractIdx int) (*instructionData, error) {
	discriminator, err := extractDiscriminator(txResp, contractIdx)
	if err != nil {
		return nil, fmt.Errorf("failed to extract discriminator: %w", err)
	}

	payload, err := extractPayload(txResp, contractIdx)
	if err != nil {
		return nil, fmt.Errorf("failed to extract payload: %w", err)
	}

	return &instructionData{
		discriminator: discriminator,
		payload:       payload,
	}, nil
}

func extractDiscriminator(txResp *model.SolTransaction, contractIdx int) ([]byte, error) {
	for _, inst := range txResp.Transaction.Message.Instructions {
		if inst.ProgramIDIndex == contractIdx {
			discRaw, err := base64.StdEncoding.DecodeString(inst.Data)
			if err != nil {
				return nil, fmt.Errorf("base64 decode discriminator: %w", err)
			}
			if len(discRaw) < 8 {
				return nil, fmt.Errorf("discriminator too short: %d", len(discRaw))
			}

			return discRaw[:8], nil
		}
	}

	return nil, fmt.Errorf("no discriminator found for contract")
}

func extractPayload(txResp *model.SolTransaction, contractIdx int) ([]byte, error) {
	for _, grp := range txResp.Meta.InnerInstructions {
		for _, inst := range grp.Instructions {
			if inst.ProgramIDIndex == contractIdx {
				if len(inst.Data) < 9 {
					return nil, fmt.Errorf("instruction data too short: %d", len(inst.Data))
				}

				raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(inst.Data))
				if err != nil {
					return nil, fmt.Errorf("base64 decode payload: %w", err)
				}

				if len(raw) < 16 {
					return nil, fmt.Errorf("decoded payload too short: %d", len(raw))
				}

				return raw[16:], nil
			}
		}
	}

	return nil, fmt.Errorf("no payload found for contract")
}

func handleInstruction(data *instructionData) error {
	switch {
	case utils.EqualDisc(data.discriminator, RegisterNodeDisc[:]):
		return handleRegisterNode(data.payload)
	//case utils.EqualDisc(data.discriminator, AddTaskDisc[:]):
	//	return handleAddTask(data.payload)
	default:
		return fmt.Errorf("unknown instruction discriminator: %s", hex.EncodeToString(data.discriminator))
	}
}

func handleRegisterNode(payload []byte) error {
	var ev model.RegisterNode
	if err := borsh.Deserialize(&ev, payload); err != nil {
		return fmt.Errorf("failed to decode payload: %w", err)
	}

	printRegisterNodeEvent(ev)
	nodeID := ev.NodeID
	nodePubKey := solana.PublicKey(ev.Node[:])
	creatorPubKey := solana.PublicKey(ev.Creator[:])
	user := db2.ReadValueEmpty[int64]("SELECT id FROM users WHERE address = $1", creatorPubKey.String())
	userID := user
	if userID == 0 {
		log.Printf("db: user %s not found, inserting new user", creatorPubKey.String())
		var err error
		userID, err = db2.InsertSQL("INSERT INTO users(address, wallet_type) VALUES ($1, $2) RETURNING id", creatorPubKey.String(), 2)
		if err != nil {
			log.Printf("db: %v", err)

			return fmt.Errorf("failed to insert user: %w", err)
		}
	}
	if user == 0 {
		return fmt.Errorf("failed to insert user: %w", fmt.Errorf("user not found"))
	}
	_, err := db2.InsertSQL(
		`INSERT INTO nodes_sol(user_id,node_id,pubkey,creator,gpu,ram,vram,os,arch)
						 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT (pubkey) DO NOTHING`,
		userID,
		nodeID,
		nodePubKey.String(),
		creatorPubKey.String(),
		ev.GPU, ev.RAM, ev.VRAM, ev.Os, ev.Arch,
	)
	if err != nil {
		log.Printf("db: %v", err)
	}

	return nil
}

func printRegisterNodeEvent(ev model.RegisterNode) {
	fmt.Println("creator =", solana.PublicKey(ev.Creator[:]))
	fmt.Println("node    =", solana.PublicKey(ev.Node[:]))
	fmt.Println("nftSeed    =", solana.PublicKey(ev.NFTSeed[:]))
	fmt.Println("node_id =", ev.NodeID)
	fmt.Println("gpu/ram/vram =", ev.GPU, ev.RAM, ev.VRAM)
	fmt.Println("os / arch        =", ev.Os, ev.Arch)
}
