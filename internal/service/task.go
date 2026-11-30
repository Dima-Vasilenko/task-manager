package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Dima-Vasilenko/task-manager/internal/domain"
	"github.com/Dima-Vasilenko/task-manager/internal/repository"
)

var (
	ErrIncorrectTask   = errors.New("incorrect task args")
	ErrIncorrectId     = errors.New("incorrect id")
	ErrTaskNotFound    = errors.New("task not found")
	ErrIncorrectUserID = errors.New("incorrect user id")
)

type TaskRepository interface {
	GetAll(ctx context.Context, userID int64) ([]domain.Task, error)
	CreateTask(ctx context.Context, req domain.CreateTaskParams) (domain.Task, error)
	GetTaskByID(ctx context.Context, id, userID int64) (domain.Task, error)
	UpdateTaskByID(ctx context.Context, id, userID int64, req domain.UpdateTaskParams) (domain.Task, error)
	DeleteTaskByID(ctx context.Context, id, userID int64) error
}

type TaskService struct {
	repo TaskRepository
}

func NewTaskService(rep TaskRepository) *TaskService {
	return &TaskService{
		repo: rep,
	}
}

func (s *TaskService) GetAll(ctx context.Context, userID int64) ([]domain.Task, error) {
	if userID <= 0 {
		return nil, ErrIncorrectUserID
	}
	tasks, err := s.repo.GetAll(ctx, userID)
	return tasks, err
}

func (s *TaskService) GetByID(ctx context.Context, id, userID int64) (domain.Task, error) {
	if userID <= 0 {
		return domain.Task{}, ErrIncorrectUserID
	}

	if id <= 0 {
		return domain.Task{}, ErrIncorrectId
	}

	task, err := s.repo.GetTaskByID(ctx, id, userID)
	if errors.Is(err, repository.ErrTaskNotFound) {
		return domain.Task{}, ErrTaskNotFound
	}

	return task, err
}

func (s *TaskService) Create(ctx context.Context, req domain.CreateTaskParams) (domain.Task, error) {
	if req.UserID <= 0 {
		return domain.Task{}, ErrIncorrectUserID
	}

	if strings.TrimSpace(req.Title) == "" {
		return domain.Task{}, ErrIncorrectTask
	}

	if req.Importance < 1 || req.Importance > 10 {
		return domain.Task{}, ErrIncorrectTask
	}

	return s.repo.CreateTask(ctx, req)
}

func (s *TaskService) Update(ctx context.Context, id, userID int64, req domain.UpdateTaskParams) (domain.Task, error) {
	if userID <= 0 {
		return domain.Task{}, ErrIncorrectUserID
	}

	if id <= 0 {
		return domain.Task{}, ErrIncorrectId
	}

	if req.Title == nil && req.Description == nil && req.Importance == nil && req.Completed == nil {
		return domain.Task{}, fmt.Errorf("no field to update %w", ErrIncorrectTask)
	}

	if req.Title != nil && strings.TrimSpace(*req.Title) == "" {
		return domain.Task{}, fmt.Errorf("incorrect title %w", ErrIncorrectTask)
	}

	if req.Importance != nil && (*req.Importance < 1 || *req.Importance > 10) {
		return domain.Task{}, fmt.Errorf("incorrect importance %w", ErrIncorrectTask)
	}

	task, err := s.repo.UpdateTaskByID(ctx, id, userID, req)
	if errors.Is(err, repository.ErrTaskNotFound) {
		return domain.Task{}, ErrTaskNotFound
	}

	return task, err
}

func (s *TaskService) Delete(ctx context.Context, id, userID int64) error {
	if userID <= 0 {
		return ErrIncorrectUserID
	}

	if id <= 0 {
		return ErrIncorrectId
	}

	err := s.repo.DeleteTaskByID(ctx, id, userID)
	if errors.Is(err, repository.ErrNothingToDelete) {
		return ErrTaskNotFound
	}

	return err
}
