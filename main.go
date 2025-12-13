package main

import (
	"context"
	"fmt"
	"log"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func main() {
	endpoint := "localhost:8333" // SeaweedFS S3 endpoint

	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4("", "", ""),
		Secure: false,
		Region: "us-east-1",
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Successfully connected to SeaweedFS S3")

	exist, err := client.BucketExists(context.Background(), "my-bucket")
	if err != nil {
		log.Fatal(err)
	}

	if !exist {
		err := client.MakeBucket(context.Background(), "my-bucket", minio.MakeBucketOptions{Region: "us-east-1"})
		if err != nil {
			log.Fatal(err)
		}
	}

	objCh := client.ListObjects(context.Background(), "my-bucket", minio.ListObjectsOptions{Recursive: true})

	for object := range objCh {
		if object.Err != nil {
			log.Fatal(object.Err)
		}
		fmt.Println("Object:", object.Key)
	}
}
