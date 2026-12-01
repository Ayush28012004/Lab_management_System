package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	labv1 "labmanagement/backend-go/proto/lab/v1"
)

func main() {
	address := os.Getenv("MASTER_GRPC_ADDRESS")
	if address == "" {
		address = "127.0.0.1:8443"
	}
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		panic(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	response, err := labv1.NewLabControlClient(conn).Login(ctx, &labv1.LoginRequest{
		Credentials: &labv1.Credentials{
			StudentId: os.Getenv("STUDENT_ID"),
			Password:  os.Getenv("STUDENT_PASSWORD"),
		},
		WorkstationHostname: os.Getenv("WORKSTATION_HOSTNAME"),
	})
	if err != nil {
		panic(err)
	}
	fmt.Printf("login ok: student=%s role=%s session=%s\n",
		response.GetStudent().GetStudentId(), response.GetStudent().GetRole(), response.GetSessionId())
}
