package share

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/yellowdking/easytier-hub/internal/config"
)

const tokenPrefix = "ethub://v1."

type JoinPayload struct {
	InstanceName  string   `json:"i,omitempty"`
	NetworkName   string   `json:"n"`
	NetworkSecret string   `json:"s"`
	Peers         []string `json:"p"`
}

func Encode(p JoinPayload) (string, error) {
	if err := validatePayload(p); err != nil {
		return "", err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("encode join payload: %w", err)
	}
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

func Decode(token string) (JoinPayload, error) {
	token = strings.TrimSpace(token)
	if !strings.HasPrefix(token, tokenPrefix) {
		return JoinPayload{}, errors.New("无效的加入口令格式")
	}
	encoded := strings.TrimPrefix(token, tokenPrefix)
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return JoinPayload{}, fmt.Errorf("解码加入口令失败: %w", err)
	}
	var p JoinPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return JoinPayload{}, fmt.Errorf("解析加入口令失败: %w", err)
	}
	if err := validatePayload(p); err != nil {
		return JoinPayload{}, err
	}
	return p, nil
}

func validatePayload(p JoinPayload) error {
	if strings.TrimSpace(p.InstanceName) != "" {
		if err := config.ValidateInstanceName(p.InstanceName); err != nil {
			return err
		}
	}
	if err := config.ValidateNetworkName(p.NetworkName); err != nil {
		return err
	}
	if err := config.ValidateSecret(p.NetworkSecret, false); err != nil {
		return err
	}
	if len(p.Peers) == 0 {
		return errors.New("加入口令缺少服务端地址")
	}
	for _, uri := range p.Peers {
		if err := config.ValidateListenerURI(uri); err != nil {
			return err
		}
	}
	return nil
}
