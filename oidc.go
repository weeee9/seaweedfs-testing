package main

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"test/storage/keycloak"

	"github.com/minio/minio-go/v7"
)

// testOIDC tests the OIDC authentication flow:
// 1. Obtain JWT token signed by Keycloak
// 2. Place the JWT token in the Authorization header of HTTP requests
// 3. SeaweedFS S3 gateway parses the token and performs basic authentication
//
// Note: It is uncertain whether this implementation follows the standard S3 OIDC authentication specification.
//
// Commented out features:
// - PresignedURL-related operations (GetObject and PutObject)
// - Reason: SeaweedFS official documentation states that JWT-based authentication does not support PresignedURL functionality
func testOIDC(ctx context.Context) {
	keycloakEndpoint := "http://keycloakx-http/auth"
	keycloakRealm := "seaweedfs-test"
	keycloakClientID := "seaweedfs-s3"
	keycloakClientSecret := "seaweedfs-s3-secret"

	keycloakAdminUsername := "admin-user"
	keycloakAdminPassword := "adminuser123"

	bucketName := "oidc-bucket"
	txtFilename := "hello.txt"
	txtFilepath := filepath.Join("data", txtFilename)
	txtObjectName := filepath.Join(keycloakAdminUsername, txtFilename)

	// pngFilename := "seaweedfs.png"
	// pngFilepath := filepath.Join("data", pngFilename)
	// pngObjectName := filepath.Join(keycloakAdminUsername, pngFilename)

	logger := slog.Default().
		With(
			"keycloak_realm", keycloakRealm,
			"keycloak_client_id", keycloakClientID,
		)

	logger.Info(
		"Creating keycloak client",
		"endpoint", keycloakEndpoint,
	)
	keycloakClient := keycloak.NewKeycloakClient(keycloakEndpoint, keycloakRealm, keycloakClientID, keycloakClientSecret)

	logger.Info(
		"Authenticate user via keycloak",
		"username", keycloakAdminUsername,
	)
	keycloakAuthResp, err := keycloakClient.AuthenticateUser(keycloakAdminUsername, keycloakAdminPassword)
	if err != nil {
		logger.Error(
			"Failed to authenticate user",
			"username", keycloakAdminUsername,
			"error", err,
		)
		return
	}
	logger.Info("Successfully authenticate user")

	logger = logger.With(
		"keycloak_susername", keycloakAdminUsername,
	)

	minioEndpoint := "localhost:8333"
	client, err := minio.New(minioEndpoint, &minio.Options{
		Transport: &BearerTokenTransport{
			Token:     keycloakAuthResp.AccessToken,
			Transport: http.DefaultTransport,
		},
		Secure: false,
	})
	if err != nil {
		logger.Error(
			"Failed to create MinIO client",
			"error", err,
		)
		return
	}
	logger.Info("Successfully connected to SeaweedFS S3")

	logger = logger.With(
		"bucket", bucketName,
	)

	// Check if bucket exists, create if not
	logger.Info("Checking if bucket exists")
	exist, err := client.BucketExists(ctx, bucketName)
	if err != nil {
		logger.Error(
			"Failed to check if bucket exists",
			"bucket", bucketName,
			"error", err,
		)
		return
	}
	if !exist {
		logger.Info("Bucket does not exist, creating bucket")
		err = client.MakeBucket(
			ctx,
			bucketName,
			minio.MakeBucketOptions{},
		)
		if err != nil {
			logger.Error(
				"Failed to create bucket",
				"error", err,
			)
			return
		}
		logger.Info("Bucket created")
	}

	// Upload a text file
	logger.Info(
		"Uploading object",
		"object", txtObjectName,
	)
	_, err = client.FPutObject(
		ctx,
		bucketName,
		txtObjectName,
		txtFilepath,
		minio.PutObjectOptions{},
	)
	if err != nil {
		logger.Error(
			"Failed to upload object",
			"object", txtObjectName,
			"error", err,
		)
		return
	}
	logger.Info(
		"Object uploaded successfully",
		"object", txtObjectName,
	)

	// Generate presigned URL and download the file
	// logger.Info(
	// 	"Generating presigned URL for object",
	// 	"object", txtObjectName,
	// )
	// url, err := client.PresignedGetObject(
	// 	ctx,
	// 	bucketName,
	// 	txtObjectName,
	// 	time.Minute,
	// 	nil,
	// )

	// if err != nil {
	// 	logger.Error(
	// 		"Failed to generate presigned URL",
	// 		"object", txtObjectName,
	// 		"error", err,
	// 	)
	// 	return
	// }
	// logger.Info(
	// 	"Downloading object using presigned URL",
	// 	"object", txtObjectName,
	// )
	// _, err = downloadObject(ctx, url.String())
	// if err != nil {
	// 	logger.Error(
	// 		"Failed to download object",
	// 		"object", txtObjectName,
	// 		"error", err,
	// 	)
	// 	return
	// }

	// Remove the uploaded object
	logger.Info(
		"Removing object",
		"object", txtObjectName,
	)
	err = client.RemoveObject(
		ctx,
		bucketName,
		txtObjectName,
		minio.RemoveObjectOptions{},
	)
	if err != nil {
		logger.Error(
			"Failed to remove object",
			"object", txtObjectName,
			"error", err,
		)
		return
	}
	logger.Info(
		"Object removed successfully",
		"object", txtObjectName,
	)

	// Check object stats after removed
	logger.Info(
		"Check object stats after removed",
		"object", txtObjectName,
	)
	_, err = client.StatObject(
		ctx,
		bucketName,
		txtObjectName,
		minio.StatObjectOptions{},
	)
	if err != nil {
		if minio.ToErrorResponse(err).Code != "NoSuchKey" {
			logger.Error(
				"Failed to stat object",
				"object", txtObjectName,
				"error", err,
			)
			return
		}
		logger.Info(
			"Object has been removed as expected",
			"object", txtObjectName,
		)
	}

	// Upload a PNG file using presigned URL
	// logger.Info(
	// 	"Uploading PNG object using presigned URL",
	// 	"object", pngObjectName,
	// )
	// uploadPresignedURL, err := client.PresignedPutObject(
	// 	ctx,
	// 	bucketName,
	// 	pngObjectName,
	// 	time.Minute,
	// )
	// if err != nil {
	// 	logger.Error(
	// 		"Failed to generate presigned PUT URL",
	// 		"object", pngObjectName,
	// 		"error", err,
	// 	)
	// 	return
	// }
	// err = uploadObject(ctx, uploadPresignedURL.String(), pngFilepath)
	// if err != nil {
	// 	logger.Error(
	// 		"Failed to upload object using presigned URL",
	// 		"object", pngObjectName,
	// 		"error", err,
	// 	)
	// 	return
	// }
	// pngObjectInfo, err := client.StatObject(
	// 	ctx,
	// 	bucketName,
	// 	pngObjectName,
	// 	minio.StatObjectOptions{},
	// )
	// if err != nil {
	// 	logger.Error(
	// 		"Failed to stat uploaded PNG object",
	// 		"object", pngObjectName,
	// 		"error", err,
	// 	)
	// 	return
	// }
	// logger.Info(
	// 	"PNG object uploaded successfully",
	// 	"object", pngObjectName,
	// 	"size", pngObjectInfo.Size,
	// )

	// // Remove the uploaded PNG object
	// logger.Info(
	// 	"Removing PNG object",
	// 	"object", pngObjectName,
	// )
	// err = client.RemoveObject(
	// 	ctx,
	// 	bucketName,
	// 	pngObjectName,
	// 	minio.RemoveObjectOptions{},
	// )
	// if err != nil {
	// 	logger.Error(
	// 		"Failed to remove PNG object",
	// 		"object", pngObjectName,
	// 		"error", err,
	// 	)
	// 	return
	// }
	// logger.Info(
	// 	"PNG object removed successfully",
	// 	"object", pngObjectName,
	// )
}
