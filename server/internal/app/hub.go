package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	ws "github.com/fasthttp/websocket"
	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"

	"batuta/internal/db"
)

var bg = context.Background()

type runnerConn struct {
	conn     *ws.Conn   // a interna: o invólucro do contrib volta para um pool
	mu       sync.Mutex // o WebSocket aceita só um escritor por vez
	profiles []string
	roots    []string // onde este runner aceita trabalhar

	waitMu  sync.Mutex
	waiting map[string]chan gitResult // operações de git à espera do runner
}

func (r *runnerConn) expect(id string) <-chan gitResult {
	ch := make(chan gitResult, 1)
	r.waitMu.Lock()
	defer r.waitMu.Unlock()
	r.waiting[id] = ch
	return ch
}

func (r *runnerConn) forget(id string) {
	r.waitMu.Lock()
	defer r.waitMu.Unlock()
	delete(r.waiting, id)
}

func (r *runnerConn) resolve(id string, res gitResult) {
	r.waitMu.Lock()
	defer r.waitMu.Unlock()
	if ch, ok := r.waiting[id]; ok {
		delete(r.waiting, id)
		ch <- res
	}
}

// abandon libera quem espera quando a conexão cai.
func (r *runnerConn) abandon() {
	r.waitMu.Lock()
	defer r.waitMu.Unlock()
	for id, ch := range r.waiting {
		delete(r.waiting, id)
		ch <- gitResult{Error: "o runner desconectou durante a operação"}
	}
}

func (r *runnerConn) send(v any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return r.conn.WriteJSON(v)
}

type hub struct {
	mu    sync.Mutex
	conns map[int64]*runnerConn
	// dispatch serializa "gravar execução + enviar" com a reconciliação do hello:
	// uma execução nunca é dada como perdida enquanto está sendo enviada.
	dispatch sync.Mutex
}

func newHub() *hub { return &hub{conns: map[int64]*runnerConn{}} }

func (h *hub) get(id int64) *runnerConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[id]
}

func (h *hub) set(id int64, rc *runnerConn) (old *runnerConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	old = h.conns[id]
	h.conns[id] = rc
	return old
}

func (h *hub) drop(id int64, rc *runnerConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[id] == rc {
		delete(h.conns, id)
	}
}

// inbound são as mensagens do runner. ID é único por envio e serve para ack e idempotência.
type inbound struct {
	gitResult
	T         string          `json:"t"` // hello | message | request | session | result | unread | live | git_result
	ID        string          `json:"id"`
	RunID     string          `json:"runId"`
	Profiles  []string        `json:"profiles"`
	Roots     []string        `json:"roots"`
	Runs      []string        `json:"runs"`
	Requests  []string        `json:"requests"`
	Role      string          `json:"role"`
	Body      string          `json:"body"`
	Kind      string          `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
	SessionID string          `json:"sessionId"`
	State     string          `json:"state"`
	CostUsd   *float64        `json:"costUsd"`
}

func (a *App) runnerWS() fiber.Handler {
	return websocket.New(func(conn *websocket.Conn) {
		r := conn.Locals(keyRunner).(db.Runner)
		rc := &runnerConn{conn: conn.Conn, waiting: map[string]chan gitResult{}}
		alive := func() { conn.SetReadDeadline(time.Now().Add(60 * time.Second)) }
		conn.SetReadLimit(4 << 20)
		conn.SetPongHandler(func(string) error { alive(); return nil })
		alive()

		var hello inbound
		if conn.ReadJSON(&hello) != nil || hello.T != "hello" {
			return
		}
		if err := a.welcome(r, rc, hello); err != nil {
			log.Printf("runner %s: %v", r.Name, err)
			return
		}
		defer func() {
			a.hub.drop(r.ID, rc)
			rc.abandon()
			_ = a.q.TouchRunner(bg, r.ID)
			a.bus.publish(change{Topic: "runners"})
		}()
		a.bus.publish(change{Topic: "runners"})
		go a.resumeFlows(r.ID)

		stop := make(chan struct{})
		defer close(stop)
		go func() {
			t := time.NewTicker(20 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					_ = a.q.TouchRunner(bg, r.ID)
					if rc.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
						return
					}
				}
			}
		}()
		for {
			var m inbound
			if err := conn.ReadJSON(&m); err != nil {
				return
			}
			alive()
			if m.T == "git_result" { // sem ack: quem pediu já desistiu ou está esperando
				rc.resolve(m.ID, m.gitResult)
				continue
			}
			if m.T == "live" { // sem ack: a próxima atualização substitui esta
				if run, err := a.q.GetRun(bg, m.RunID); err == nil && run.RunnerID == r.ID && run.State == db.RunsStateRunning {
					a.bus.publish(change{Topic: "live", ItemID: run.ItemID, Live: &live{Kind: m.Kind, Text: m.Body}})
				} else if turn, err := a.q.GetTurn(bg, m.RunID); err == nil && turn.RunnerID == r.ID && turn.State == db.AssistantTurnsStateRunning {
					a.bus.publish(change{Topic: "live", onlyTo: turn.UserID, Live: &live{Kind: m.Kind, Text: m.Body}})
				}
				continue
			}
			if err := a.handleInbound(r, m); err != nil {
				// Sem ack: o runner reenvia depois de reconectar.
				log.Printf("runner %s, mensagem %s: %v", r.Name, m.T, err)
				return
			}
			if rc.send(fiber.Map{"t": "ack", "id": m.ID}) != nil {
				return
			}
		}
	})
}

// welcome acerta o estado depois de uma queda de qualquer um dos lados.
func (a *App) welcome(r db.Runner, rc *runnerConn, hello inbound) error {
	a.hub.dispatch.Lock()
	defer a.hub.dispatch.Unlock()
	if hello.Profiles == nil {
		hello.Profiles = []string{}
	}
	rc.profiles, rc.roots = hello.Profiles, hello.Roots
	if err := a.q.TouchRunner(bg, r.ID); err != nil {
		return err
	}
	running, err := a.q.RunningOnRunner(bg, r.ID)
	if err != nil {
		return err
	}
	for _, run := range running {
		if !slices.Contains(hello.Runs, run.ID) {
			if err := a.endRun(bg, run, db.RunsStateFailed, nil, "o runner foi reiniciado durante a execução. Retome para continuar de onde parou."); err != nil {
				return err
			}
		}
	}
	turns, err := a.q.TurnsOnRunner(bg, r.ID)
	if err != nil {
		return err
	}
	for _, turn := range turns {
		if !slices.Contains(hello.Runs, turn.ID) {
			if err := a.endTurn(turn, db.AssistantTurnsStateFailed, nil, "o runner foi reiniciado durante a resposta"); err != nil {
				return err
			}
		}
	}
	if err := rc.send(fiber.Map{"t": "welcome"}); err != nil {
		return err
	}
	for _, id := range hello.Runs {
		if turn, err := a.q.GetTurn(bg, id); err == nil && turn.State == db.AssistantTurnsStateRunning && turn.RunnerID == r.ID {
			continue
		}
		if run, err := a.q.GetRun(bg, id); err != nil || run.State != db.RunsStateRunning || run.RunnerID != r.ID {
			if err := rc.send(fiber.Map{"t": "stop", "runId": id}); err != nil {
				return err
			}
		}
	}
	for _, id := range hello.Requests { // respondidas enquanto o runner estava fora
		if q, err := a.q.GetRequest(bg, id); err == nil && q.State == db.RequestsStateAnswered {
			if err := rc.send(fiber.Map{"t": "answer", "requestId": id, "response": q.Response}); err != nil {
				return err
			}
		}
	}
	if old := a.hub.set(r.ID, rc); old != nil {
		old.conn.Close()
	}
	return nil
}

func (a *App) handleInbound(r db.Runner, m inbound) error {
	if turn, err := a.q.GetTurn(bg, m.RunID); err == nil && turn.RunnerID == r.ID {
		return a.handleTurn(turn, m)
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	run, err := a.q.GetRun(bg, m.RunID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && run.RunnerID != r.ID) {
		log.Printf("runner %s: execução desconhecida %q ignorada", r.Name, m.RunID)
		return nil
	}
	if err != nil {
		return err
	}
	switch m.T {
	case "message":
		switch m.Role {
		case "assistant", "tool", "system", "thinking", "output":
		default:
			return nil
		}
		if _, err := a.q.CreateMessage(bg, db.CreateMessageParams{ExtID: m.ID, ItemID: run.ItemID, RunID: &run.ID, Role: db.MessagesRole(m.Role), Body: m.Body, Actor: agentName(run)}); err != nil {
			return err
		}
		a.bus.publish(change{Topic: "messages", ItemID: run.ItemID})
	case "session":
		return a.q.SetRunSession(bg, db.SetRunSessionParams{SdkSessionID: &m.SessionID, ID: run.ID})
	case "request":
		if run.State != db.RunsStateRunning || (m.Kind != "question" && m.Kind != "permission") {
			return nil
		}
		n, err := a.q.CreateRequest(bg, db.CreateRequestParams{ID: m.ID, ItemID: run.ItemID, RunID: &run.ID, Kind: db.RequestsKind(m.Kind), Payload: m.Payload})
		if err != nil {
			return err
		}
		if n > 0 {
			a.announce(run.ItemID, m.Kind)
		}
	case "unread":
		go a.redeliver(run, m.Body)
	case "result":
		state := db.RunsState(m.State)
		if state != db.RunsStateDone && state != db.RunsStateStopped {
			state = db.RunsStateFailed
		}
		if err := a.endRun(bg, run, state, m.CostUsd, m.Error); err != nil {
			return err
		}
		if run.FlowID != nil {
			go a.dispatchFlow(*run.FlowID) // fora deste laço, que precisa continuar lendo o runner
		}
	}
	return nil
}
