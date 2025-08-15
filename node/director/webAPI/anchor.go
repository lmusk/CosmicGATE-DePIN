package webAPI

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log"
	"p2pGenerate/model"
	"p2pGenerate/utils"
	"strings"

	"github.com/gagliardetto/solana-go"
	"github.com/gofiber/fiber/v2"
	"github.com/near/borsh-go"
)

var (
	Contract         = "4HT4D74NjcEAdM6qbCEkmFmec2qZyVEG4njfv5oavzje"
	RegisterNodeDisc = utils.AnchorDiscriminator("register_node")
	AddTaskDisc      = utils.AnchorDiscriminator("add_task")
)

func webhookAnchorHandler(c *fiber.Ctx) error {
	var env model.SolTransaction
	var raw string
	var discRaw []byte
	foundDisc, found := false, false
	contractIdx := -1

	err := c.BodyParser(&env)
	if err != nil {
		log.Printf("Failed to parse request body: %v", err)

		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}

	for i, key := range env.Transaction.Message.Accounts {
		if key == Contract {
			contractIdx = i
			fmt.Printf("contract %s found at index %d\n", Contract, contractIdx)

			break
		}
	}

	if contractIdx == -1 {
		log.Printf("contract %s not found in account keys", Contract)

		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "contract not found in account keys"})
	}

	for _, inst := range env.Transaction.Message.Instructions {
		if inst.ProgramIDIndex == contractIdx {
			discRaw, err = base64.StdEncoding.DecodeString(inst.Data)
			if err != nil {
				log.Printf("base58 decode: %v \n", err)

				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "failed to decode instruction data"})
			}
			foundDisc = true

			break
		}
	}

	for _, grp := range env.Meta.InnerInstructions {
		for _, inst := range grp.Instructions {
			if inst.ProgramIDIndex == contractIdx {
				raw = inst.Data
				found = true

				break
			}
		}
		if found {
			break
		}
	}

	if !found || !foundDisc {
		log.Printf("no instruction data found for contract %s", Contract)

		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "no instruction data found"})
	}

	if len(raw) < 9 {
		log.Printf("instruction data too short: %d \n", len(raw))

		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "instruction data too short"})
	}

	draw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		log.Printf("base58 decode: %v \n", err)

		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "failed to decode instruction data"})
	}

	disc := discRaw[:8]
	payload := draw[16:]

	switch {
	case utils.EqualDisc(disc, RegisterNodeDisc[:]):
		err = handleRegisterNode(payload)
	case utils.EqualDisc(disc, AddTaskDisc[:]):
		err = handleAddTask(payload)
	default:
		err = fmt.Errorf("unknown instruction discriminator: %s", hex.EncodeToString(disc))
	}

	if err != nil {
		log.Printf("handleRegisterNode: %v \n", err)

		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "failed to incoming event"})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"ok": true,
	})
}

func handleAddTask(_ []byte) error {
	return fmt.Errorf("handleAddTask not implemented yet")
}

func handleRegisterNode(payload []byte) error {
	var ev model.RegisterNode
	if err := borsh.Deserialize(&ev, payload); err != nil {
		log.Printf("borsh decode: %v \n", err)

		return fmt.Errorf("failed to decode payload: %w", err)
	}
	fmt.Println("creator =", solana.PublicKey(ev.Creator[:]))
	fmt.Println("node    =", solana.PublicKey(ev.Node[:]))
	fmt.Println("nftSeed    =", solana.PublicKey(ev.NFTSeed[:]))
	fmt.Println("node_id =", ev.NodeID)
	fmt.Println("cpu/mem/storage =", ev.GPU, ev.RAM, ev.VRAM)
	fmt.Println("os / arch        =", ev.Os, ev.Arch)

	return nil
}
