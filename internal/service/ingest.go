package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"time"

	"nmea-event-router/internal/config"
	"nmea-event-router/internal/ingest"
	"nmea-event-router/internal/model"
	"nmea-event-router/internal/router"
	"nmea-event-router/internal/store"
)

// IngestService orchestrates the inbound message pipeline.
type IngestService struct {
	repo      *store.Repository
	verifier  *ingest.Verifier
	engine    *router.Engine
	extractor *router.ContentExtractor
	logger    *log.Logger
}

// NewIngestService returns an IngestService.
func NewIngestService(repo *store.Repository, verifier *ingest.Verifier, engine *router.Engine, logger *log.Logger) *IngestService {
	return &IngestService{
		repo:      repo,
		verifier:  verifier,
		engine:    engine,
		extractor: router.NewContentExtractor(),
		logger:    logger,
	}
}

// NewRequestID returns a random request identifier.
func NewRequestID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// IngestNMEA processes an NMEA request through the pipeline.
func (s *IngestService) IngestNMEA(req ingest.NMEARequest) (string, string, error) {
	return s.ingestNMEA(context.Background(), req)
}

// IngestNMEAContext processes an NMEA request through the pipeline with a context.
func (s *IngestService) IngestNMEAContext(ctx context.Context, req ingest.NMEARequest) (string, string, error) {
	return s.ingestNMEA(ctx, req)
}

func (s *IngestService) ingestNMEA(ctx context.Context, req ingest.NMEARequest) (string, string, error) {
	requestID := NewRequestID()

	dev, err := s.verifier.Verify(ingest.Credentials{DeviceID: req.DeviceID, Token: req.DeviceToken})
	if err != nil {
		s.recordError(requestID, model.StageCredential, codeForCred(err), err.Error(), req.DeviceID)
		return requestID, "", err
	}

	if err := ingest.ValidateNMEARequest(&req); err != nil {
		s.recordError(requestID, model.StageValidate, model.CodeValidationError, err.Error(), req.DeviceID)
		return requestID, "", err
	}

	sentence, err := ingest.NewNMEASentence(req.NMEASentence)
	if err != nil {
		code := model.CodeChecksumError
		if errors.Is(err, ingest.ErrParse) {
			code = model.CodeParseError
		}
		s.recordError(requestID, model.StageParse, code, err.Error(), req.NMEASentence)
		return requestID, "", err
	}
	pos, err := sentence.Parse()
	if err != nil {
		code := model.CodeParseError
		if errors.Is(err, ingest.ErrCoordinate) {
			code = model.CodeCoordinateOutOfRange
		}
		s.recordError(requestID, model.StageParse, code, err.Error(), req.NMEASentence)
		return requestID, "", err
	}

	rm := &model.RawMessage{
		RequestID:        requestID,
		DeviceID:         dev.DeviceID,
		Protocol:         model.ProtocolNMEA,
		RawPayload:       req.NMEASentence,
		ProcessingStatus: model.StatusValidating,
		ReceivedAt:       time.Now().UTC(),
	}

	content := pos.ContentMap()
	matchCtx := router.NewMatchContext(dev.DeviceID, "position", content)
	outcomes, err := s.engine.Route(matchCtx)
	if err != nil {
		s.recordError(requestID, model.StageRoute, model.CodeInternalError, err.Error(), req.NMEASentence)
		return requestID, "", err
	}
	select {
	case <-ctx.Done():
		return requestID, "", nil
	default:
	}

	if err := s.persistNMEA(rm, pos, outcomes, dev.DeviceID); err != nil {
		s.recordError(requestID, model.StageStore, model.CodeInternalError, err.Error(), req.NMEASentence)
		return requestID, "", err
	}
	return requestID, "", nil
}

// IngestEvent processes an event request through the pipeline.
func (s *IngestService) IngestEvent(req ingest.EventRequest) (string, string, error) {
	requestID := NewRequestID()

	dev, err := s.verifier.Verify(ingest.Credentials{DeviceID: req.DeviceID, Token: req.DeviceToken})
	if err != nil {
		s.recordError(requestID, model.StageCredential, codeForCred(err), err.Error(), req.DeviceID)
		return requestID, "", err
	}

	evt, err := ingest.ValidateEvent(&req, config.MaxPayloadBytes())
	if err != nil {
		code := model.CodeValidationError
		if errors.Is(err, ingest.ErrUnsupported) {
			code = model.CodeUnsupportedEventType
		}
		s.recordError(requestID, model.StageValidate, code, err.Error(), req.DeviceID)
		return requestID, "", err
	}

	// Idempotency check before any storage.
	exists, err := s.repo.EventExistsByID(evt.EventID)
	if err != nil {
		s.recordError(requestID, model.StageValidate, model.CodeInternalError, err.Error(), evt.EventID)
		return requestID, evt.EventID, err
	}
	if exists {
		s.recordError(requestID, model.StageValidate, model.CodeDuplicateEventID, ingest.ErrDuplicate.Error(), evt.EventID)
		return requestID, evt.EventID, ingest.ErrDuplicate
	}

	content := map[string]string{}
	for k, v := range evt.Payload {
		content[k] = anyString(v)
	}
	flattened := s.extractor.Flatten(evt.Payload)
	for k, v := range flattened {
		content[k] = v
	}
	ctx := router.NewMatchContext(dev.DeviceID, evt.EventType, content)
	outcomes, err := s.engine.Route(ctx)
	if err != nil {
		s.recordError(requestID, model.StageRoute, model.CodeInternalError, err.Error(), evt.EventID)
		return requestID, evt.EventID, err
	}

	rm := &model.RawMessage{
		RequestID:        requestID,
		DeviceID:         dev.DeviceID,
		Protocol:         model.ProtocolEvent,
		RawPayload:       evt.PayloadRaw,
		ProcessingStatus: model.StatusValidating,
		ReceivedAt:       time.Now().UTC(),
	}
	if err := s.persistEvent(rm, evt, outcomes, dev.DeviceID); err != nil {
		s.recordError(requestID, model.StageStore, model.CodeInternalError, err.Error(), evt.EventID)
		return requestID, evt.EventID, err
	}
	return requestID, evt.EventID, nil
}

func (s *IngestService) persistNMEA(rm *model.RawMessage, pos *ingest.Position, outcomes []router.RouteOutcome, deviceID string) error {
	return s.repo.WithTx(func(tx *sql.Tx) error {
		rawID, err := store.InsertRawMessageTx(tx, rm)
		if err != nil {
			return err
		}
		p := &model.Position{
			DeviceID:     deviceID,
			RawMessageID: rawID,
			NMEASentence: rm.RawPayload,
			Latitude:     pos.Latitude,
			Longitude:    pos.Longitude,
			FixTime:      pos.FixTime,
			SpeedKn:      pos.SpeedKn,
			Course:       pos.Course,
			Status:       pos.Status,
			CreatedAt:    time.Now().UTC(),
		}
		if _, err := store.InsertPositionTx(tx, p); err != nil {
			return err
		}
		if err := persistRouteResults(tx, rawID, "", outcomes); err != nil {
			return err
		}
		return store.UpdateRawMessageStatusTx(tx, rawID, model.StatusSucceeded, "")
	})
}

func (s *IngestService) persistEvent(rm *model.RawMessage, evt *ingest.EventInput, outcomes []router.RouteOutcome, deviceID string) error {
	return s.repo.WithTx(func(tx *sql.Tx) error {
		rawID, err := store.InsertRawMessageTx(tx, rm)
		if err != nil {
			return err
		}
		e := &model.Event{
			EventID:      evt.EventID,
			DeviceID:     deviceID,
			RawMessageID: rawID,
			EventType:    evt.EventType,
			OccurredAt:   evt.OccurredAt,
			PayloadJSON:  evt.PayloadRaw,
			CreatedAt:    time.Now().UTC(),
		}
		if _, err := store.InsertEventTx(tx, e); err != nil {
			return err
		}
		if err := persistRouteResults(tx, rawID, evt.EventID, outcomes); err != nil {
			return err
		}
		return store.UpdateRawMessageStatusTx(tx, rawID, model.StatusSucceeded, "")
	})
}

func persistRouteResults(tx store.Executor, rawID int64, eventID string, outcomes []router.RouteOutcome) error {
	for _, o := range outcomes {
		rr := &model.RouteResult{
			RawMessageID: rawID,
			EventID:      eventID,
			RuleID:       o.Rule.ID,
			Matched:      o.Result.Matched,
			Action:       o.Result.Action,
			Target:       o.Result.Target,
			Delivered:    o.Result.Delivered,
			Detail:       o.Result.Detail,
			CreatedAt:    time.Now().UTC(),
		}
		if _, err := store.InsertRouteResultTx(tx, rr); err != nil {
			return err
		}
	}
	return nil
}

func (s *IngestService) recordError(requestID, stage, code, message, context string) {
	l := &model.ErrorLog{
		RequestID: requestID,
		Stage:     stage,
		Code:      code,
		Message:   message,
		Context:   context,
		CreatedAt: time.Now().UTC(),
	}
	if err := s.repo.InsertErrorLog(l); err != nil {
		s.logger.Printf("failed to record error log: %v", err)
	}
}

func codeForCred(err error) string {
	switch err {
	case ingest.ErrInvalidToken:
		return model.CodeInvalidCredentials
	case ingest.ErrDeviceDisabled:
		return model.CodeInvalidCredentials
	default:
		return model.CodeInvalidCredentials
	}
}

func anyString(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprintf("%.6f", t)
	case bool:
		return fmt.Sprintf("%t", t)
	default:
		return fmt.Sprintf("%v", t)
	}
}
