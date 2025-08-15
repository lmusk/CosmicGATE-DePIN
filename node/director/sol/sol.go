package sol

import (
	"context"
	"fmt"
	"math"
	"os"

	"github.com/blocto/solana-go-sdk/client"
	"github.com/blocto/solana-go-sdk/common"
	"github.com/blocto/solana-go-sdk/program/associated_token_account"
	"github.com/blocto/solana-go-sdk/program/token"
	"github.com/blocto/solana-go-sdk/types"
	"github.com/gagliardetto/solana-go/rpc"
)

var (
	feePayer       types.Account
	tokenAuthority types.Account
	tokenMint      common.PublicKey
)

type SolanaClient struct {
	Client *client.Client
}

var Client *SolanaClient

func InitializeSolanaClient() error {
	var err error
	feePayer, err = types.AccountFromBase58(os.Getenv("SOLANA_PRIVATE_KEY"))
	if err != nil {
		return fmt.Errorf("failed to load fee payer account: %w", err)
	}
	tokenAuthority = feePayer
	tokenMint = common.PublicKeyFromString(os.Getenv("SOLANA_TOKEN_ADDRESS"))
	solanaClient := client.NewClient(rpc.DevNet_RPC)
	if solanaClient == nil {
		return fmt.Errorf("failed to create Solana client")
	}
	Client = &SolanaClient{
		Client: solanaClient,
	}

	return nil
}

func SendTokensWithRentCheck(
	recipient common.PublicKey,
	amount float64,
	decimals uint8,
) (string, error) {

	tokenAmount := uint64(amount * math.Pow10(int(decimals)))

	senderATA, _, _ := common.FindAssociatedTokenAddress(tokenAuthority.PublicKey, tokenMint)
	recipientATA, _, _ := common.FindAssociatedTokenAddress(recipient, tokenMint)

	var instructions []types.Instruction

	// Verify sender ATA exists
	senderInfo, err := Client.Client.GetAccountInfo(context.Background(), senderATA.ToBase58())
	if err != nil || senderInfo.Data == nil {
		return "", fmt.Errorf("sender ATA doesn't exist or has no tokens, cannot proceed with transfer")
	}

	// Check recipient ATA (Corrected!)
	recipientInfo, err := Client.Client.GetAccountInfo(context.Background(), recipientATA.ToBase58())
	if err != nil || recipientInfo.Data == nil {
		fmt.Println("Recipient ATA does not exist, creating it...")
		createATA := associated_token_account.Create(associated_token_account.CreateParam{
			Funder:                 feePayer.PublicKey,
			Owner:                  recipient,
			Mint:                   tokenMint,
			AssociatedTokenAccount: recipientATA,
		})
		instructions = append(instructions, createATA)
	}

	// Add token transfer instruction
	transferTokens := token.TransferChecked(token.TransferCheckedParam{
		From:     senderATA,
		To:       recipientATA,
		Auth:     tokenAuthority.PublicKey,
		Mint:     tokenMint,
		Amount:   tokenAmount,
		Decimals: decimals,
	})
	instructions = append(instructions, transferTokens)

	recentBH, err := Client.Client.GetLatestBlockhash(context.Background())
	if err != nil {
		return "", fmt.Errorf("failed to get latest blockhash: %w", err)
	}

	tx, err := types.NewTransaction(types.NewTransactionParam{
		Signers: []types.Account{feePayer, tokenAuthority},
		Message: types.NewMessage(types.NewMessageParam{
			FeePayer:        feePayer.PublicKey,
			RecentBlockhash: recentBH.Blockhash,
			Instructions:    instructions,
		}),
	})
	if err != nil {
		return "", fmt.Errorf("failed to create transaction: %w", err)
	}

	sig, err := Client.Client.SendTransaction(context.Background(), tx)
	if err != nil {
		return "", fmt.Errorf("failed to send transaction: %w", err)
	}

	return sig, nil
}
