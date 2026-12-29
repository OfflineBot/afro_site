package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"afro/internal/store"

	"github.com/gofiber/fiber/v2"
)

const (
	maxName   = 120
	maxNote   = 1000
	maxScores = 200
)

type server struct {
	st    *store.Store
	token string
}

func hash(password string) string {
	sum := sha256.Sum256([]byte("afro:" + password))
	return hex.EncodeToString(sum[:])
}

func New(st *store.Store, adminPassword string) *fiber.App {
	s := &server{st: st, token: hash(adminPassword)}

	app := fiber.New(fiber.Config{ErrorHandler: errorHandler, BodyLimit: 256 * 1024})

	api := app.Group("/api")
	api.Get("/health", func(c *fiber.Ctx) error { return c.JSON(fiber.Map{"ok": true}) })
	api.Post("/login", s.login)
	api.Get("/session", s.session)

	api.Get("/groups", s.listGroups)
	api.Get("/models", s.listModels)
	api.Get("/tasks", s.listTasks)
	api.Get("/scores", s.listScores)
	api.Post("/submissions", s.createSubmission)

	admin := api.Group("", s.requireAdmin)
	admin.Get("/submissions", s.listSubmissions)
	admin.Post("/submissions/:id/approve", s.approveSubmission)
	admin.Delete("/submissions/:id", s.rejectSubmission)

	admin.Post("/groups", s.createGroup)
	admin.Put("/groups/order", s.reorderGroups)
	admin.Patch("/groups/:id", s.renameGroup)
	admin.Delete("/groups/:id", s.requirePassword, s.deleteGroup)

	admin.Post("/models", s.createModel)
	admin.Put("/models/order", s.reorderModels)
	admin.Patch("/models/:id", s.updateModel)
	admin.Delete("/models/:id", s.requirePassword, s.deleteModel)

	admin.Post("/tasks", s.createTask)
	admin.Put("/tasks/order", s.reorderTasks)
	admin.Patch("/tasks/:id", s.renameTask)
	admin.Delete("/tasks/:id", s.requirePassword, s.deleteTask)

	admin.Put("/scores", s.setScore)

	return app
}

func (s *server) login(c *fiber.Ctx) error {
	var body struct {
		Password string `json:"password"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if !s.passwordOK(body.Password) {
		return fiber.NewError(fiber.StatusUnauthorized, "wrong password")
	}
	return c.JSON(fiber.Map{"token": s.token})
}

func (s *server) passwordOK(password string) bool {
	return subtle.ConstantTimeCompare([]byte(hash(password)), []byte(s.token)) == 1
}

func (s *server) session(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"admin": s.isAdmin(c)})
}

func (s *server) isAdmin(c *fiber.Ctx) bool {
	bearer := strings.TrimPrefix(c.Get("Authorization"), "Bearer ")
	return subtle.ConstantTimeCompare([]byte(bearer), []byte(s.token)) == 1
}

func (s *server) requireAdmin(c *fiber.Ctx) error {
	if !s.isAdmin(c) {
		return fiber.NewError(fiber.StatusUnauthorized, "login required")
	}
	return c.Next()
}

func (s *server) requirePassword(c *fiber.Ctx) error {
	if !s.passwordOK(c.Get("X-Admin-Password")) {
		return fiber.NewError(fiber.StatusForbidden, "wrong password")
	}
	return c.Next()
}

func (s *server) listGroups(c *fiber.Ctx) error {
	v, err := s.st.Groups(c.Context())
	return respond(c, v, err)
}

func (s *server) createGroup(c *fiber.Ctx) error {
	name, err := parseName(c)
	if err != nil {
		return err
	}
	v, err := s.st.CreateGroup(c.Context(), name)
	return created(c, v, err)
}

func (s *server) renameGroup(c *fiber.Ctx) error {
	id, err := param(c, "id")
	if err != nil {
		return err
	}
	name, err := parseName(c)
	if err != nil {
		return err
	}
	v, err := s.st.RenameGroup(c.Context(), id, name)
	return respond(c, v, err)
}

func (s *server) deleteGroup(c *fiber.Ctx) error {
	return s.remove(c, s.st.DeleteGroup)
}

func (s *server) reorderGroups(c *fiber.Ctx) error {
	return s.reorder(c, s.st.ReorderGroups, s.listGroups)
}

func (s *server) listModels(c *fiber.Ctx) error {
	v, err := s.st.Models(c.Context())
	return respond(c, v, err)
}

func (s *server) createModel(c *fiber.Ctx) error {
	var body struct {
		Name    string `json:"name"`
		GroupID *int   `json:"group_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	name, err := cleanName(body.Name)
	if err != nil {
		return err
	}
	v, err := s.st.CreateModel(c.Context(), name, body.GroupID)
	return created(c, v, err)
}

func (s *server) updateModel(c *fiber.Ctx) error {
	id, err := param(c, "id")
	if err != nil {
		return err
	}
	var body struct {
		Name    string `json:"name"`
		Note    string `json:"note"`
		GroupID *int   `json:"group_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	name, err := cleanName(body.Name)
	if err != nil {
		return err
	}
	note, err := cleanNote(body.Note)
	if err != nil {
		return err
	}
	v, err := s.st.UpdateModel(c.Context(), id, name, note, body.GroupID)
	return respond(c, v, err)
}

func (s *server) deleteModel(c *fiber.Ctx) error {
	return s.remove(c, s.st.DeleteModel)
}

func (s *server) reorderModels(c *fiber.Ctx) error {
	return s.reorder(c, s.st.ReorderModels, s.listModels)
}

func (s *server) listTasks(c *fiber.Ctx) error {
	v, err := s.st.Tasks(c.Context())
	return respond(c, v, err)
}

func (s *server) createTask(c *fiber.Ctx) error {
	name, err := parseName(c)
	if err != nil {
		return err
	}
	v, err := s.st.CreateTask(c.Context(), name)
	return created(c, v, err)
}

func (s *server) renameTask(c *fiber.Ctx) error {
	id, err := param(c, "id")
	if err != nil {
		return err
	}
	name, err := parseName(c)
	if err != nil {
		return err
	}
	v, err := s.st.RenameTask(c.Context(), id, name)
	return respond(c, v, err)
}

func (s *server) deleteTask(c *fiber.Ctx) error {
	return s.remove(c, s.st.DeleteTask)
}

func (s *server) reorderTasks(c *fiber.Ctx) error {
	return s.reorder(c, s.st.ReorderTasks, s.listTasks)
}

func (s *server) listScores(c *fiber.Ctx) error {
	v, err := s.st.Scores(c.Context())
	return respond(c, v, err)
}

func (s *server) setScore(c *fiber.Ctx) error {
	var body store.Score
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if body.Value != nil {
		if *body.Value < 0 || *body.Value > 100 {
			return fiber.NewError(fiber.StatusBadRequest, "value must be 0-100")
		}
		body.Computed = true
	}
	if body.Value == nil && !body.Computed {
		if err := s.st.DeleteScore(c.Context(), body.ModelID, body.TaskID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		return c.SendStatus(fiber.StatusNoContent)
	}
	if err := s.st.SetScore(c.Context(), body); err != nil {
		return err
	}
	return c.JSON(body)
}

func (s *server) listSubmissions(c *fiber.Ctx) error {
	v, err := s.st.Submissions(c.Context())
	return respond(c, v, err)
}

func (s *server) createSubmission(c *fiber.Ctx) error {
	var body store.Submission
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	group, err := cleanName(body.Group)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "group: "+err.(*fiber.Error).Message)
	}
	model, err := cleanName(body.Model)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "model: "+err.(*fiber.Error).Message)
	}
	note, err := cleanNote(body.Note)
	if err != nil {
		return err
	}
	if len(body.Scores) > maxScores {
		return fiber.NewError(fiber.StatusBadRequest, "too many scores")
	}
	scores := make(map[string]float64, len(body.Scores))
	for name, value := range body.Scores {
		if value < 0 || value > 100 {
			return fiber.NewError(fiber.StatusBadRequest, "scores: "+name+" must be 0-100")
		}
		scores[strings.TrimSpace(name)] = value
	}
	v, err := s.st.CreateSubmission(c.Context(), store.Submission{
		Group: group, Model: model, Note: note, Scores: scores,
	})
	return created(c, v, err)
}

func (s *server) approveSubmission(c *fiber.Ctx) error {
	id, err := param(c, "id")
	if err != nil {
		return err
	}
	var body struct {
		Model *string `json:"model"`
		Group *string `json:"group"`
		Note  *string `json:"note"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&body); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "invalid body")
		}
	}
	var o store.Override
	if body.Model != nil {
		name, err := cleanName(*body.Model)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "model: "+err.(*fiber.Error).Message)
		}
		o.Model = &name
	}
	if body.Group != nil {
		name, err := cleanName(*body.Group)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "group: "+err.(*fiber.Error).Message)
		}
		o.Group = &name
	}
	if body.Note != nil {
		note, err := cleanNote(*body.Note)
		if err != nil {
			return err
		}
		o.Note = &note
	}
	v, err := s.st.ApproveSubmission(c.Context(), id, o)
	return respond(c, v, err)
}

func (s *server) rejectSubmission(c *fiber.Ctx) error {
	return s.remove(c, s.st.DeleteSubmission)
}

func (s *server) remove(c *fiber.Ctx, del func(context.Context, int) error) error {
	id, err := param(c, "id")
	if err != nil {
		return err
	}
	if err := del(c.Context(), id); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *server) reorder(c *fiber.Ctx, apply func(context.Context, []int) error, list fiber.Handler) error {
	var body struct {
		IDs []int `json:"ids"`
	}
	if err := c.BodyParser(&body); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	if len(body.IDs) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "ids are required")
	}
	if err := apply(c.Context(), body.IDs); err != nil {
		return err
	}
	return list(c)
}

func parseName(c *fiber.Ctx) (string, error) {
	var body struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil {
		return "", fiber.NewError(fiber.StatusBadRequest, "invalid body")
	}
	return cleanName(body.Name)
}

func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", fiber.NewError(fiber.StatusBadRequest, "name is required")
	}
	if utf8.RuneCountInString(name) > maxName {
		return "", fiber.NewError(fiber.StatusBadRequest, "name is too long")
	}
	return name, nil
}

func cleanNote(raw string) (string, error) {
	note := strings.TrimSpace(raw)
	if utf8.RuneCountInString(note) > maxNote {
		return "", fiber.NewError(fiber.StatusBadRequest, "note is too long")
	}
	return note, nil
}

func param(c *fiber.Ctx, key string) (int, error) {
	id, err := strconv.Atoi(c.Params(key))
	if err != nil {
		return 0, fiber.NewError(fiber.StatusBadRequest, "invalid "+key)
	}
	return id, nil
}

func respond[T any](c *fiber.Ctx, v T, err error) error {
	if err != nil {
		return err
	}
	return c.JSON(v)
}

func created[T any](c *fiber.Ctx, v T, err error) error {
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(v)
}

func errorHandler(c *fiber.Ctx, err error) error {
	var unknown store.UnknownTaskError
	switch {
	case errors.Is(err, store.ErrNotFound):
		err = fiber.NewError(fiber.StatusNotFound, "not found")
	case errors.Is(err, store.ErrConflict):
		err = fiber.NewError(fiber.StatusConflict, "name already exists")
	case errors.Is(err, store.ErrInvalidRef):
		err = fiber.NewError(fiber.StatusBadRequest, "unknown model, group or task")
	case errors.Is(err, store.ErrModelExists):
		err = fiber.NewError(fiber.StatusConflict, "model already exists")
	case errors.Is(err, store.ErrQueueFull):
		err = fiber.NewError(fiber.StatusTooManyRequests, "too many pending submissions")
	case errors.As(err, &unknown):
		err = fiber.NewError(fiber.StatusBadRequest, unknown.Error())
	}
	var fe *fiber.Error
	if !errors.As(err, &fe) {
		fe = fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
}
