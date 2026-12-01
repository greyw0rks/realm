package gnochain

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	rpc "github.com/gnolang/gno/tm2/pkg/bft/rpc/client"
)

const (
	Project    = "gno.land/r/realm/project/v1"
	Verify     = "gno.land/r/realm/verify/v1"
	Bounties   = "gno.land/r/realm/bounties/v1"
	Governance = "gno.land/r/realm/governance/v1"
	Treasury   = "gno.land/r/realm/treasury/v1"
)

var packagePath = regexp.MustCompile(`^gno\.land/[pr]/[a-z0-9_]+(/[a-z0-9_]+)+$`)
var filename = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,100}\.gno$`)

func ValidPath(path string) bool { return len(path) <= 128 && packagePath.MatchString(path) }
func ValidFile(name string) bool { return filename.MatchString(name) && !strings.Contains(name, "..") }
func TestFile(name string) bool {
	return strings.HasSuffix(name, "_test.gno") || strings.HasSuffix(name, "_filetest.gno")
}

type Chain struct {
	RPC            *rpc.RPCClient
	ID             string
	AnchorHeight   int64
	ExpectedAnchor string
}

type Snapshot struct {
	ChainID     string `json:"chainId"`
	Height      int64  `json:"height"`
	GenesisHash string `json:"genesisHash"`
}

func (c Chain) Snapshot(ctx context.Context) (Snapshot, error) {
	status, err := c.RPC.Status(ctx, nil)
	if err != nil {
		return Snapshot{}, fmt.Errorf("Gno status: %w", err)
	}
	if status.NodeInfo.Network != c.ID {
		return Snapshot{}, fmt.Errorf("expected chain %q, RPC reports %q", c.ID, status.NodeInfo.Network)
	}
	anchorHeight := c.AnchorHeight
	block, err := c.RPC.Block(ctx, &anchorHeight)
	if err != nil {
		return Snapshot{}, fmt.Errorf("Gno anchor block: %w", err)
	}
	if block.BlockMeta == nil || status.SyncInfo.CatchingUp || status.SyncInfo.LatestBlockHeight < anchorHeight {
		return Snapshot{}, errors.New("Gno RPC has not reached the configured anchor")
	}
	hash := hex.EncodeToString(block.BlockMeta.BlockID.Hash)
	if hash == "" || c.ExpectedAnchor != "" && c.ExpectedAnchor != hash {
		return Snapshot{}, errors.New("Gno anchor block does not match configuration")
	}
	return Snapshot{ChainID: c.ID, Height: status.SyncInfo.LatestBlockHeight, GenesisHash: hash}, nil
}

func (c Chain) query(ctx context.Context, endpoint string, data string, height int64) ([]byte, error) {
	result, err := c.RPC.ABCIQueryWithOptions(ctx, "vm/"+endpoint, []byte(data), rpc.ABCIQueryOptions{Height: height})
	if err != nil {
		return nil, err
	}
	if result.Response.Error != nil {
		return nil, fmt.Errorf("%s: %s", result.Response.Error, result.Response.Log)
	}
	return result.Response.Data, nil
}

func (c Chain) Eval(ctx context.Context, path, expression string, height int64, output any) error {
	data, err := c.query(ctx, "qeval_json", path+"."+expression, height)
	if err != nil {
		return err
	}
	var envelope struct {
		Results []struct {
			Value struct {
				String string `json:"value"`
			} `json:"V"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	if len(envelope.Results) != 1 || envelope.Results[0].Value.String == "" {
		return errors.New("expected a single Gno string result")
	}
	return json.Unmarshal([]byte(envelope.Results[0].Value.String), output)
}

func (c Chain) Sources(ctx context.Context, path string, height int64) (map[string]string, error) {
	if !ValidPath(path) {
		return nil, errors.New("invalid Gno package path")
	}
	list, err := c.query(ctx, "qfile", path, height)
	if err != nil {
		return nil, err
	}
	files := make(map[string]string)
	total := 0
	for _, name := range strings.Fields(string(list)) {
		if !ValidFile(name) || TestFile(name) {
			continue
		}
		file, err := c.query(ctx, "qfile", path+"/"+name, height)
		if err != nil {
			return nil, err
		}
		total += len(file)
		if total > 256*1024 || len(files) >= 40 {
			return nil, errors.New("package exceeds source snapshot limits")
		}
		files[name] = string(file)
	}
	if len(files) == 0 {
		return nil, errors.New("no Gno sources returned by node")
	}
	return files, nil
}
