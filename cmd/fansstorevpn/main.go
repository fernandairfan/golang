package main

import (
  "context"
  "log"
  "os"
  "os/signal"
  "syscall"

  "fansstorevpn/internal/bot"
  "fansstorevpn/internal/config"
  "fansstorevpn/internal/store"
)

func main(){
  cfg,err:=config.Load("config.json")
  if err!=nil { log.Fatal(err) }

  st,err:=store.Open("bot-state.json")
  if err!=nil { log.Fatal(err) }

  svc,err:=bot.New(cfg,st)
  if err!=nil { log.Fatal(err) }

  ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM)
  defer stop()

  log.Println("FANSSTOREVPN Go bot started")
  if err:=svc.Start(ctx); err!=nil { log.Fatal(err) }
}
