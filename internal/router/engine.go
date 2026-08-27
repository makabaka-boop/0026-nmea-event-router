package router

import (
	"log"
	"sort"
	"sync"

	"nmea-event-router/internal/model"
	"nmea-event-router/internal/store"
)

// Engine loads rules, matches contexts and executes actions.
type Engine struct {
	repo     *store.Repository
	matcher  *Matcher
	executor *ActionExecutor
}

// NewEngine returns an Engine.
func NewEngine(repo *store.Repository, logger *log.Logger) *Engine {
	return &Engine{
		repo:     repo,
		matcher:  NewMatcher(),
		executor: NewActionExecutor(logger),
	}
}

// RouteResult is the persisted outcome for a single rule evaluation.
type RouteOutcome struct {
	Rule   model.RouteRule
	Result model.RouteResult
}

// Route evaluates all enabled rules for a context and returns match outcomes.
// Rules are evaluated in priority order (lowest priority number first).
func (e *Engine) Route(ctx MatchContext) ([]RouteOutcome, error) {
	rules, err := e.repo.ListEnabledRules()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(rules, func(i, j int) bool { return rules[i].Priority < rules[j].Priority })
	var outcomes []RouteOutcome
	var wg sync.WaitGroup
	for _, rule := range rules {
		matched := e.matcher.Match(rule, ctx)
		outcome := RouteOutcome{Rule: rule}
		outcome.Result = model.RouteResult{
			RuleID:  rule.ID,
			Matched: matched,
			Action:  rule.Action,
		}
		if matched {
			if rule.Action == model.ActionLogAlert {
				wg.Add(1)
			}
			ex := e.executor.Execute(rule, ctx, &wg)
			outcome.Result.Delivered = ex.Delivered
			outcome.Result.Target = ex.Target
			outcome.Result.Detail = ex.Detail
		} else {
			outcome.Result.Delivered = model.DeliveredPending
		}
		outcomes = append(outcomes, outcome)
	}
	wg.Wait()
	return outcomes, nil
}
