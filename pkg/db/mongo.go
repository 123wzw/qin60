package db

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type MongoManager struct {
	client         *mongo.Client
	db             *mongo.Database
	playersCol     *mongo.Collection
	matchesCol     *mongo.Collection
	leaderboardCol *mongo.Collection
}

type PlayerRecord struct {
	ID             string `bson:"_id"`
	Name           string `bson:"name"`
	MMR            int    `bson:"mmr"`
	TotalGames     int    `bson:"total_games"`
	Wins           int    `bson:"wins"`
	Losses         int    `bson:"losses"`
	CrewmateGames  int    `bson:"crewmate_games"`
	ImpostorGames  int    `bson:"impostor_games"`
	CrewmateWins   int    `bson:"crewmate_wins"`
	ImpostorWins   int    `bson:"impostor_wins"`
	TasksCompleted int    `bson:"tasks_completed"`
	Kills          int    `bson:"kills"`
	CreatedAt      int64  `bson:"created_at"`
	UpdatedAt      int64  `bson:"updated_at"`
}

type MatchRecord struct {
	ID         string        `bson:"_id"`
	RoomID     string        `bson:"room_id"`
	Players    []MatchPlayer `bson:"players"`
	WinnerRole int           `bson:"winner_role"`
	Duration   int64         `bson:"duration"`
	Timestamp  int64         `bson:"timestamp"`
}

type MatchPlayer struct {
	PlayerID       string `bson:"player_id"`
	Role           int    `bson:"role"`
	IsAlive        bool   `bson:"is_alive"`
	TasksCompleted int    `bson:"tasks_completed"`
	Kills          int    `bson:"kills"`
}

func NewMongoManager(uri, dbName string) (*MongoManager, error) {
	client, err := mongo.Connect(context.Background(), options.Client().ApplyURI(uri))
	if err != nil {
		return nil, err
	}
	db := client.Database(dbName)
	m := &MongoManager{
		client:         client,
		db:             db,
		playersCol:     db.Collection("players"),
		matchesCol:     db.Collection("matches"),
		leaderboardCol: db.Collection("leaderboard"),
	}
	return m, nil
}

func (m *MongoManager) SavePlayerRecord(record *PlayerRecord) error {
	_, err := m.playersCol.InsertOne(context.Background(), record)
	return err
}

func (m *MongoManager) GetPlayerRecord(playerID string) (*PlayerRecord, error) {
	var record PlayerRecord
	err := m.playersCol.FindOne(context.Background(), bson.M{"_id": playerID}).Decode(&record)
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (m *MongoManager) UpdatePlayerMMR(playerID string, delta int) error {
	_, err := m.playersCol.UpdateOne(
		context.Background(),
		bson.M{"_id": playerID},
		bson.M{
			"$inc": bson.M{"mmr": delta},
			"$set": bson.M{"updated_at": time.Now().Unix()},
		},
	)
	return err
}

func (m *MongoManager) SaveMatchRecord(record *MatchRecord) error {
	_, err := m.matchesCol.InsertOne(context.Background(), record)
	return err
}

func (m *MongoManager) GetLeaderboard(sortBy string, limit int64) ([]PlayerRecord, error) {
	sortDir := -1
	opts := options.Find().SetSort(bson.D{{Key: sortBy, Value: sortDir}}).SetLimit(limit)
	cursor, err := m.leaderboardCol.Find(context.Background(), bson.M{}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(context.Background())
	var results []PlayerRecord
	if err := cursor.All(context.Background(), &results); err != nil {
		return nil, err
	}
	return results, nil
}

func (m *MongoManager) GetPlayerStats(playerID string) (*PlayerRecord, error) {
	var record PlayerRecord
	err := m.playersCol.FindOne(context.Background(), bson.M{"_id": playerID}).Decode(&record)
	if err != nil {
		return nil, err
	}
	return &record, nil
}
