package mongodb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"picoservice/internal/dao"
	"picoservice/internal/entities"
)

const mediaCollection = "media"

// MediaStore persists media metadata in MongoDB.
type MediaStore struct {
	collection *mongo.Collection
}

var _ dao.MediaDAO = (*MediaStore)(nil)

// NewMediaStore returns a media store backed by client.
func NewMediaStore(client *Client) *MediaStore {
	return &MediaStore{collection: client.collection(mediaCollection)}
}

type mediaDocument struct {
	ID              bson.ObjectID `bson:"_id"`
	OrgID           string        `bson:"orgId"`
	UserID          string        `bson:"userId"`
	Name            string        `bson:"name"`
	ObjectKey       string        `bson:"objectKey"`
	ContentType     string        `bson:"contentType"`
	Size            int64         `bson:"size"`
	Status          string        `bson:"status"`
	Disposition     string        `bson:"disposition,omitempty"`
	ExpiresAt       *time.Time    `bson:"expiresAt,omitempty"`
	UploadStartedAt time.Time     `bson:"uploadStartedAt"`
	PendingSize     *int64        `bson:"pendingSize,omitempty"`
	Tags            []string      `bson:"tags"`
	CreatedAt       time.Time     `bson:"createdAt"`
	UpdatedAt       time.Time     `bson:"updatedAt"`
}

func (d mediaDocument) media() entities.Media {
	tags := d.Tags
	if tags == nil {
		tags = []string{}
	}
	disposition := entities.MediaDisposition(d.Disposition)
	if disposition == "" {
		disposition = entities.MediaDispositionAuto
	}
	return entities.Media{
		ID:              d.ID.Hex(),
		OrgID:           d.OrgID,
		UserID:          d.UserID,
		Name:            d.Name,
		ObjectKey:       d.ObjectKey,
		ContentType:     d.ContentType,
		Size:            d.Size,
		Status:          entities.MediaStatus(d.Status),
		Disposition:     disposition,
		ExpiresAt:       d.ExpiresAt,
		UploadStartedAt: d.UploadStartedAt,
		PendingSize:     d.PendingSize,
		Tags:            tags,
		CreatedAt:       d.CreatedAt,
		UpdatedAt:       d.UpdatedAt,
	}
}

// Insert stores a media record and returns it with its generated ID.
func (s *MediaStore) Insert(ctx context.Context, media entities.Media) (entities.Media, error) {
	tags := media.Tags
	if tags == nil {
		tags = []string{}
	}
	disposition := media.Disposition
	if disposition == "" {
		disposition = entities.MediaDispositionAuto
	}

	document := mediaDocument{
		ID:              bson.NewObjectID(),
		OrgID:           media.OrgID,
		UserID:          media.UserID,
		Name:            media.Name,
		ObjectKey:       media.ObjectKey,
		ContentType:     media.ContentType,
		Size:            media.Size,
		Status:          string(media.Status),
		Disposition:     string(disposition),
		ExpiresAt:       media.ExpiresAt,
		UploadStartedAt: media.UploadStartedAt,
		PendingSize:     media.PendingSize,
		Tags:            tags,
		CreatedAt:       media.CreatedAt,
		UpdatedAt:       media.UpdatedAt,
	}

	if _, err := s.collection.InsertOne(ctx, document); err != nil {
		return entities.Media{}, fmt.Errorf("insert media: %w", err)
	}
	return document.media(), nil
}

// FindByID returns media scoped to orgID. Deleting records are hidden.
func (s *MediaStore) FindByID(ctx context.Context, orgID, id string) (entities.Media, error) {
	objectID, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return entities.Media{}, entities.ErrMediaNotFound
	}

	var document mediaDocument
	err = s.collection.FindOne(ctx, bson.M{
		"_id":    objectID,
		"orgId":  orgID,
		"status": bson.M{"$ne": string(entities.MediaStatusDeleting)},
	}).Decode(&document)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return entities.Media{}, entities.ErrMediaNotFound
	}
	if err != nil {
		return entities.Media{}, fmt.Errorf("find media: %w", err)
	}
	return document.media(), nil
}

// List returns media for an organization ordered by creation time. Tags use
// any-match semantics.
func (s *MediaStore) List(ctx context.Context, filter dao.MediaFilter) ([]entities.Media, error) {
	query := bson.M{
		"orgId":  filter.OrgID,
		"status": bson.M{"$ne": string(entities.MediaStatusDeleting)},
	}
	if len(filter.Tags) > 0 {
		query["tags"] = bson.M{"$in": filter.Tags}
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(int64(filter.Limit)).
		SetSkip(int64(filter.Offset))

	cursor, err := s.collection.Find(ctx, query, opts)
	if err != nil {
		return nil, fmt.Errorf("list media: %w", err)
	}

	var documents []mediaDocument
	if err := cursor.All(ctx, &documents); err != nil {
		_ = cursor.Close(ctx)
		return nil, fmt.Errorf("decode media: %w", err)
	}
	if err := cursor.Close(ctx); err != nil {
		return nil, fmt.Errorf("close media cursor: %w", err)
	}

	items := make([]entities.Media, 0, len(documents))
	for _, document := range documents {
		items = append(items, document.media())
	}
	return items, nil
}

// Update applies optional changes to media scoped to orgID.
func (s *MediaStore) Update(ctx context.Context, orgID, id string, update dao.MediaUpdate) (entities.Media, error) {
	objectID, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return entities.Media{}, entities.ErrMediaNotFound
	}

	set := bson.M{"updatedAt": update.UpdatedAt}
	unset := bson.M{}
	if update.Name != nil {
		set["name"] = *update.Name
	}
	if update.Tags != nil {
		set["tags"] = *update.Tags
	}
	if update.Disposition != nil {
		set["disposition"] = string(*update.Disposition)
	}
	if update.ExpiresAt != nil {
		set["expiresAt"] = *update.ExpiresAt
	}
	if update.ClearExpiry {
		unset["expiresAt"] = ""
	}
	if update.UploadStartedAt != nil {
		set["uploadStartedAt"] = *update.UploadStartedAt
	}
	if update.Size != nil {
		set["size"] = *update.Size
	}
	if update.ContentType != nil {
		set["contentType"] = *update.ContentType
	}
	if update.PendingSize != nil {
		set["pendingSize"] = *update.PendingSize
	}
	if update.ClearPending {
		unset["pendingSize"] = ""
	}
	if update.Status != nil {
		set["status"] = string(*update.Status)
	}

	updateDocument := bson.M{"$set": set}
	if len(unset) > 0 {
		updateDocument["$unset"] = unset
	}

	var document mediaDocument
	err = s.collection.FindOneAndUpdate(
		ctx,
		bson.M{
			"_id":    objectID,
			"orgId":  orgID,
			"status": bson.M{"$ne": string(entities.MediaStatusDeleting)},
		},
		updateDocument,
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&document)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return entities.Media{}, entities.ErrMediaNotFound
	}
	if err != nil {
		return entities.Media{}, fmt.Errorf("update media: %w", err)
	}
	return document.media(), nil
}

// SetDeleting hides a media record and returns it. It is idempotent for records
// already in the deleting state.
func (s *MediaStore) SetDeleting(ctx context.Context, orgID, id string, at time.Time) (entities.Media, error) {
	objectID, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return entities.Media{}, entities.ErrMediaNotFound
	}

	var document mediaDocument
	err = s.collection.FindOneAndUpdate(
		ctx,
		bson.M{
			"_id":   objectID,
			"orgId": orgID,
			"status": bson.M{"$in": []string{
				string(entities.MediaStatusPending),
				string(entities.MediaStatusReady),
				string(entities.MediaStatusDeleting),
			}},
		},
		bson.M{"$set": bson.M{
			"status":    string(entities.MediaStatusDeleting),
			"updatedAt": at,
		}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&document)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return entities.Media{}, entities.ErrMediaNotFound
	}
	if err != nil {
		return entities.Media{}, fmt.Errorf("set media deleting: %w", err)
	}
	return document.media(), nil
}

// ListExpired returns ready media whose expiry has passed.
func (s *MediaStore) ListExpired(ctx context.Context, now time.Time, limit int) ([]entities.Media, error) {
	return s.listDue(ctx, bson.M{
		"status":    string(entities.MediaStatusReady),
		"expiresAt": bson.M{"$lte": now},
	}, bson.D{{Key: "expiresAt", Value: 1}, {Key: "_id", Value: 1}}, limit)
}

// ListStalePending returns upload intents that were never completed.
func (s *MediaStore) ListStalePending(ctx context.Context, before time.Time, limit int) ([]entities.Media, error) {
	return s.listDue(ctx, bson.M{
		"status":    string(entities.MediaStatusPending),
		"createdAt": bson.M{"$lte": before},
	}, bson.D{{Key: "createdAt", Value: 1}, {Key: "_id", Value: 1}}, limit)
}

// ListDeleting returns records awaiting cleanup.
func (s *MediaStore) ListDeleting(ctx context.Context, limit int) ([]entities.Media, error) {
	return s.listDue(ctx, bson.M{
		"status": string(entities.MediaStatusDeleting),
	}, bson.D{{Key: "_id", Value: 1}}, limit)
}

func (s *MediaStore) listDue(ctx context.Context, query bson.M, sort bson.D, limit int) ([]entities.Media, error) {
	cursor, err := s.collection.Find(ctx, query, options.Find().
		SetSort(sort).
		SetLimit(int64(limit)))
	if err != nil {
		return nil, fmt.Errorf("list media cleanup: %w", err)
	}

	var documents []mediaDocument
	if err := cursor.All(ctx, &documents); err != nil {
		_ = cursor.Close(ctx)
		return nil, fmt.Errorf("decode media cleanup: %w", err)
	}
	if err := cursor.Close(ctx); err != nil {
		return nil, fmt.Errorf("close media cleanup cursor: %w", err)
	}

	items := make([]entities.Media, 0, len(documents))
	for _, document := range documents {
		items = append(items, document.media())
	}
	return items, nil
}

// Delete permanently removes a media record that is in the deleting state.
func (s *MediaStore) Delete(ctx context.Context, id string) error {
	objectID, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil
	}
	if _, err := s.collection.DeleteOne(ctx, bson.M{
		"_id":    objectID,
		"status": string(entities.MediaStatusDeleting),
	}); err != nil {
		return fmt.Errorf("delete media: %w", err)
	}
	return nil
}
