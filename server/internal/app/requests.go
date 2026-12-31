package app

import (
	"encoding/json"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"batuta/internal/db"
)

func (a *App) listRequests(c fiber.Ctx) error {
	rs, err := a.q.ListOpenRequests(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(rs)
}

type answer struct {
	Behavior string            `json:"behavior,omitempty"` // permissão: allow | deny
	Always   bool              `json:"always,omitempty"`   // vale até o fim da execução
	Message  string            `json:"message,omitempty"`
	Answers  map[string]string `json:"answers,omitempty"` // pergunta: texto -> resposta
}

func (a *App) answerRequest(c fiber.Ctx) error {
	in, err := body[answer](c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	rq, err := a.q.GetRequest(ctx, c.Params("id"))
	if err != nil {
		return err
	}
	var transcript []string // perguntas e respostas, para aparecerem na conversa
	switch rq.Kind {
	case db.RequestsKindPermission:
		if in.Behavior != "allow" && in.Behavior != "deny" {
			return bad("responda permitir ou negar")
		}
		in.Answers = nil
	case db.RequestsKindPlan:
		in = answer{Behavior: in.Behavior, Message: strings.TrimSpace(in.Message)}
		switch {
		case in.Behavior == "allow":
			transcript = append(transcript, strings.TrimSpace("Plano aprovado.\n\n"+in.Message))
		case in.Behavior == "deny" && in.Message != "":
			transcript = append(transcript, "Mudanças no plano:\n\n"+in.Message)
		default:
			return bad("aprove o plano ou diga o que mudar")
		}
	case db.RequestsKindQuestion:
		var p struct {
			Questions []struct {
				Question string `json:"question"`
			} `json:"questions"`
		}
		if err := json.Unmarshal(rq.Payload, &p); err != nil {
			return err
		}
		for _, q := range p.Questions {
			if strings.TrimSpace(in.Answers[q.Question]) == "" {
				return bad("responda todas as perguntas")
			}
			transcript = append(transcript, q.Question+"\n→ "+in.Answers[q.Question])
		}
		in = answer{Answers: in.Answers}
	default:
		in = answer{} // aviso: só dispensar
	}
	encoded, err := json.Marshal(in)
	if err != nil {
		return err
	}
	resp := json.RawMessage(encoded)
	isPlan := rq.Kind == db.RequestsKindPlan
	notice := !isPlan && rq.Kind != db.RequestsKindQuestion && rq.Kind != db.RequestsKindPermission
	var run db.Run // avisos não dependem de uma execução
	if !notice {
		if run, err = a.q.GetRun(ctx, *rq.RunID); err != nil {
			return err
		}
	}
	name := user(c).Username
	err = a.tx(ctx, func(q *db.Queries) error {
		n, err := q.AnswerRequest(ctx, db.AnswerRequestParams{Response: &resp, AnsweredBy: &name, ID: rq.ID})
		if err != nil {
			return err
		}
		if n == 0 {
			return conflict("essa pendência já foi encerrada")
		}
		if notice {
			return nil
		}
		if isPlan {
			if err := answerPlan(ctx, q, *run.FlowID, in); err != nil {
				return err
			}
		}
		if len(transcript) > 0 {
			if _, err := q.CreateMessage(ctx, db.CreateMessageParams{ExtID: uuid.NewString(), ItemID: rq.ItemID, RunID: rq.RunID, Role: db.MessagesRoleUser, Body: strings.Join(transcript, "\n\n"), Actor: name}); err != nil {
				return err
			}
		}
		return logEvent(ctx, q, userActor(c), run.ProjectID, &rq.ItemID, string(rq.Kind)+"_answered", fiber.Map{"request": rq.Payload, "response": in})
	})
	if err != nil {
		return err
	}
	a.bus.publish(change{Topic: "messages", ItemID: rq.ItemID})
	a.bus.publish(change{Topic: "requests", ItemID: rq.ItemID})
	a.bus.publish(change{Topic: "items", ItemID: rq.ItemID})
	if isPlan {
		a.dispatchFlow(*run.FlowID)
	} else if !notice {
		if rc := a.hub.get(run.RunnerID); rc != nil {
			// Se falhar, a resposta gravada é reenviada quando o runner reconectar.
			_ = rc.send(fiber.Map{"t": "answer", "requestId": rq.ID, "response": resp})
		}
	}
	return c.SendStatus(fiber.StatusNoContent)
}
