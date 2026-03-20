package store

import (
  "encoding/json"
  "fmt"
  "math/rand"
  "os"
  "sync"
  "time"
)

type PendingDeposit struct {
  UniqueCode string `json:"unique_code"`
  UserID int64 `json:"user_id"`
  Amount int64 `json:"amount"`
  OriginalAmount int64 `json:"original_amount"`
  CreatedAtUnix int64 `json:"created_at_unix"`
  Status string `json:"status"`
  QRMessageID int64 `json:"qr_message_id"`
}

type state struct {
  Users map[int64]int64 `json:"users"`
  PendingDeposits map[string]PendingDeposit `json:"pending_deposits"`
  Transactions map[string]bool `json:"transactions"`
}

type Store struct {
  mu sync.Mutex
  path string
  data state
}

func Open(path string)(*Store,error){
  s:=&Store{path:path,data:state{
    Users:map[int64]int64{},
    PendingDeposits:map[string]PendingDeposit{},
    Transactions:map[string]bool{},
  }}
  if b,err:=os.ReadFile(path); err==nil && len(b)>0 {
    if err:=json.Unmarshal(b,&s.data); err!=nil { return nil,err }
  }
  return s,nil
}

func (s *Store) saveLocked() error {
  b,err:=json.MarshalIndent(s.data,"","  ")
  if err!=nil { return err }
  return os.WriteFile(s.path,b,0o600)
}

func (s *Store) EnsureUser(userID int64) error {
  s.mu.Lock()
  defer s.mu.Unlock()
  if _,ok:=s.data.Users[userID]; !ok { s.data.Users[userID]=0 }
  return s.saveLocked()
}

func (s *Store) GetBalance(userID int64)(int64,error){
  s.mu.Lock()
  defer s.mu.Unlock()
  return s.data.Users[userID],nil
}

func (s *Store) AddBalance(userID,amount int64,referenceID string) error {
  s.mu.Lock()
  defer s.mu.Unlock()
  if s.data.Transactions[referenceID] { return nil }
  s.data.Users[userID]+=amount
  s.data.Transactions[referenceID]=true
  return s.saveLocked()
}

func (s *Store) CreatePendingDeposit(userID,originalAmount int64,qrMessageID int64)(*PendingDeposit,error){
  s.mu.Lock()
  defer s.mu.Unlock()
  final,err:=s.generateUniqueAmountLocked(originalAmount)
  if err!=nil { return nil,err }
  p:=PendingDeposit{
    UniqueCode: fmt.Sprintf("user-%d-%d",userID,time.Now().UnixMilli()),
    UserID: userID,
    Amount: final,
    OriginalAmount: originalAmount,
    CreatedAtUnix: time.Now().UnixMilli(),
    Status: "pending",
    QRMessageID: qrMessageID,
  }
  s.data.PendingDeposits[p.UniqueCode]=p
  return &p,s.saveLocked()
}

func (s *Store) generateUniqueAmountLocked(base int64)(int64,error){
  rand.Seed(time.Now().UnixNano())
  for i:=0;i<30;i++ {
    c:=base+int64(rand.Intn(900)+100)
    found:=false
    for _,p:= range s.data.PendingDeposits {
      if p.Status=="pending" && p.Amount==c {
        found=true
        break
      }
    }
    if !found { return c,nil }
  }
  return 0,fmt.Errorf("failed to create unique amount")
}

func (s *Store) ListPendingDeposits()([]PendingDeposit,error){
  s.mu.Lock()
  defer s.mu.Unlock()
  out:=make([]PendingDeposit,0,len(s.data.PendingDeposits))
  for _,p:= range s.data.PendingDeposits {
    if p.Status=="pending" { out=append(out,p) }
  }
  return out,nil
}

func (s *Store) DeletePendingDeposit(uniqueCode string) error {
  s.mu.Lock()
  defer s.mu.Unlock()
  delete(s.data.PendingDeposits,uniqueCode)
  return s.saveLocked()
}
