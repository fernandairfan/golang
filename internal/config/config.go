package config

import (
  "encoding/json"
  "fmt"
  "os"
)

type PaymentConfig struct {
  BaseURL string `json:"base_url"`
  MerchantID string `json:"merchant_id"`
  Token string `json:"token"`
}

type Config struct {
  BotToken string `json:"bot_token"`
  AdminIDs []int64 `json:"admin_ids"`
  NamaStore string `json:"nama_store"`
  GroupID int64 `json:"group_id"`
  Port int `json:"port"`
  DataQRIS string `json:"data_qris"`
  Payment PaymentConfig `json:"payment"`
  PollIntervalSeconds int `json:"poll_interval_seconds"`
  DepositExpiryMinute int `json:"deposit_expiry_minutes"`
}

func Load(path string) (*Config,error){
  b,err:=os.ReadFile(path)
  if err!=nil { return nil,fmt.Errorf("read config: %w",err) }
  var c Config
  if err:=json.Unmarshal(b,&c); err!=nil { return nil,fmt.Errorf("parse config: %w",err) }
  if c.NamaStore=="" { c.NamaStore="FANSSTOREVPN" }
  if c.Payment.BaseURL=="" { c.Payment.BaseURL="https://gopay.autoftbot.com/api/backend" }
  if c.PollIntervalSeconds<=0 { c.PollIntervalSeconds=15 }
  if c.DepositExpiryMinute<=0 { c.DepositExpiryMinute=5 }
  return &c,nil
}
