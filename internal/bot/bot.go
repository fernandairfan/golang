package bot

import (
  "bytes"
  "context"
  "encoding/json"
  "fmt"
  "io"
  "log"
  "net/http"
  "net/url"
  "strconv"
  "strings"
  "time"

  "fansstorevpn/internal/config"
  "fansstorevpn/internal/payment"
  "fansstorevpn/internal/store"
)

type Service struct {
  cfg *config.Config
  httpClient *http.Client
  baseAPI string
  store *store.Store
  paymentClient *payment.Client
  awaitAmount map[int64]bool
  offset int64
}

type updateResponse struct {
  OK bool `json:"ok"`
  Result []struct {
    UpdateID int64 `json:"update_id"`
    Message *struct {
      MessageID int64 `json:"message_id"`
      Chat struct{ ID int64 `json:"id"` } `json:"chat"`
      From struct{
        ID int64 `json:"id"`
        FirstName string `json:"first_name"`
      } `json:"from"`
      Text string `json:"text"`
    } `json:"message"`
  } `json:"result"`
}

type sendMessageResponse struct {
  OK bool `json:"ok"`
  Result struct{
    MessageID int64 `json:"message_id"`
  } `json:"result"`
}

func New(cfg *config.Config, st *store.Store)(*Service,error){
  return &Service{
    cfg: cfg,
    httpClient: &http.Client{Timeout:30*time.Second},
    baseAPI: fmt.Sprintf("https://api.telegram.org/bot%s",cfg.BotToken),
    store: st,
    paymentClient: payment.NewClient(cfg.Payment.BaseURL,cfg.Payment.Token,cfg.Payment.MerchantID),
    awaitAmount: map[int64]bool{},
  },nil
}

func (s *Service) Start(ctx context.Context) error {
  go s.runPaymentPoller(ctx)
  for {
    select {
    case <-ctx.Done():
      return nil
    default:
    }
    updates,err:=s.getUpdates(ctx)
    if err!=nil {
      log.Printf("getUpdates: %v",err)
      time.Sleep(3*time.Second)
      continue
    }
    for _,upd:= range updates.Result {
      if upd.UpdateID>=s.offset { s.offset=upd.UpdateID+1 }
      if upd.Message==nil { continue }
      if err:=s.handleMessage(upd.Message.Chat.ID,upd.Message.From.ID,upd.Message.From.FirstName,upd.Message.Text); err!=nil {
        log.Printf("handleMessage: %v",err)
      }
    }
  }
}

func (s *Service) handleMessage(chatID,userID int64,firstName,text string) error {
  if err:=s.store.EnsureUser(userID); err!=nil { return err }
  text=strings.TrimSpace(text)
  switch {
  case text=="/start" || text=="/menu":
    return s.reply(chatID,fmt.Sprintf("Halo %s\n\n%s siap digunakan.\nPerintah:\n/topup\n/saldo",firstName,s.cfg.NamaStore))
  case text=="/saldo":
    saldo,err:=s.store.GetBalance(userID)
    if err!=nil { return err }
    return s.reply(chatID,fmt.Sprintf("Saldo kamu: Rp %d",saldo))
  case text=="/topup":
    s.awaitAmount[userID]=true
    return s.reply(chatID,"Masukkan nominal top up, contoh: 10000")
  case s.awaitAmount[userID]:
    amount,err:=strconv.ParseInt(text,10,64)
    if err!=nil || amount<=0 {
      return s.reply(chatID,"Nominal tidak valid. Kirim angka saja.")
    }
    delete(s.awaitAmount,userID)
    return s.createDeposit(chatID,userID,amount)
  default:
    return nil
  }
}

func (s *Service) createDeposit(chatID,userID,amount int64) error {
  sentID,err:=s.replyWithMessageID(chatID,"Membuat permintaan top up...")
  if err!=nil { return err }
  p,err:=s.store.CreatePendingDeposit(userID,amount,sentID)
  if err!=nil { return err }
  fee:=p.Amount-p.OriginalAmount
  return s.reply(chatID,fmt.Sprintf("Detail Pembayaran\n\nJumlah: Rp %d\nTop Up: Rp %d\nBiaya Admin: Rp %d\nWaktu: %d menit\n\nBayar sesuai nominal agar terdeteksi otomatis oleh AutoFT.",p.Amount,p.OriginalAmount,fee,s.cfg.DepositExpiryMinute))
}

func (s *Service) runPaymentPoller(ctx context.Context){
  t:=time.NewTicker(time.Duration(s.cfg.PollIntervalSeconds)*time.Second)
  defer t.Stop()
  for {
    select {
    case <-ctx.Done():
      return
    case <-t.C:
      s.checkPending(ctx)
    }
  }
}

func (s *Service) checkPending(ctx context.Context){
  pending,err:=s.store.ListPendingDeposits()
  if err!=nil || len(pending)==0 { return }
  trxs,err:=s.paymentClient.FetchTransactions(ctx)
  if err!=nil {
    log.Printf("fetch autoft transactions: %v",err)
    return
  }
  for _,p:= range pending {
    created:=time.UnixMilli(p.CreatedAtUnix)
    if time.Since(created)>time.Duration(s.cfg.DepositExpiryMinute)*time.Minute {
      _=s.reply(p.UserID,"Pembayaran expired. Ulangi /topup untuk membuat QR baru.")
      _=s.store.DeletePendingDeposit(p.UniqueCode)
      continue
    }
    for _,trx:= range trxs {
      if !payment.IsSuccessfulStatus(trx.Status) || trx.Amount!=p.Amount {
        continue
      }
      tt,err:=payment.ParseProviderTime(trx.Time)
      if err==nil && tt.Before(created.Add(-1*time.Minute)) {
        continue
      }
      ref:=trx.ID
      if ref=="" { ref=p.UniqueCode }
      if err:=s.store.AddBalance(p.UserID,p.OriginalAmount,ref); err!=nil {
        continue
      }
      bal,_:=s.store.GetBalance(p.UserID)
      fee:=p.Amount-p.OriginalAmount
      _=s.reply(p.UserID,fmt.Sprintf("Pembayaran berhasil\n\nDeposit: Rp %d\nBiaya Admin: Rp %d\nTotal Bayar: Rp %d\nSaldo sekarang: Rp %d",p.OriginalAmount,fee,p.Amount,bal))
      if s.cfg.GroupID!=0 {
        _=s.reply(s.cfg.GroupID,fmt.Sprintf("Top up masuk\nUser ID: %d\nNominal: Rp %d\nProvider Ref: %s\nIssuer: %s\nType: %s",p.UserID,p.OriginalAmount,ref,trx.Issuer,trx.PaymentType))
      }
      _=s.store.DeletePendingDeposit(p.UniqueCode)
      break
    }
  }
}

func (s *Service) getUpdates(ctx context.Context)(*updateResponse,error){
  form:=url.Values{}
  form.Set("timeout","25")
  form.Set("offset",strconv.FormatInt(s.offset,10))
  req,err:=http.NewRequestWithContext(ctx,http.MethodPost,s.baseAPI+"/getUpdates",strings.NewReader(form.Encode()))
  if err!=nil { return nil,err }
  req.Header.Set("Content-Type","application/x-www-form-urlencoded")
  resp,err:=s.httpClient.Do(req)
  if err!=nil { return nil,err }
  defer resp.Body.Close()
  b,_:=io.ReadAll(resp.Body)
  var out updateResponse
  if err:=json.Unmarshal(b,&out); err!=nil { return nil,fmt.Errorf("decode getUpdates: %w: %s",err,string(b)) }
  return &out,nil
}

func (s *Service) reply(chatID int64,text string) error {
  _,err:=s.replyWithMessageID(chatID,text)
  return err
}

func (s *Service) replyWithMessageID(chatID int64,text string)(int64,error){
  payload:=map[string]any{"chat_id":chatID,"text":text}
  b,_:=json.Marshal(payload)
  resp,err:=s.httpClient.Post(s.baseAPI+"/sendMessage","application/json",bytes.NewReader(b))
  if err!=nil { return 0,err }
  defer resp.Body.Close()
  body,_:=io.ReadAll(resp.Body)
  var out sendMessageResponse
  if err:=json.Unmarshal(body,&out); err!=nil { return 0,fmt.Errorf("decode sendMessage: %w: %s",err,string(body)) }
  return out.Result.MessageID,nil
}
