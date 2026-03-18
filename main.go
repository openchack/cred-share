package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
)

const credShareDir = ".cred-share"
const publicKeyFile = "public_key"
const privateKeyFile = "private_key"

var typeFlag = flag.String("type", "text", "Type of data to send (text or file)")

type Metadata struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
}

type EncryptedData struct {
	Metadata      Metadata `json:"metadata"`
	EncryptedData string   `json:"encrypted_data"`
}

func main() {
	if len(os.Args) < 2 {
		showHelp()
		return
	}

	command := os.Args[1]

	switch command {
	case "help":
		showHelp()
	case "keygen":
		handleKeygen()
	case "receive":
		handleReceive()
	case "send":
		// Parse arguments manually for send command
		sendType := "text" // default
		for i := 2; i < len(os.Args); i++ {
			if os.Args[i] == "-type=file" {
				sendType = "file"
				break
			} else if os.Args[i] == "-type=text" {
				sendType = "text"
				break
			}
		}
		handleSend(sendType)
	default:
		fmt.Printf("Unknown command: %s\n\n", command)
		showHelp()
		os.Exit(1)
	}
}

func showHelp() {
	fmt.Println("cred-share - Secure credential sharing tool")
	fmt.Println()
	fmt.Println("USAGE:")
	fmt.Println("    cred-share <command>")
	fmt.Println()
	fmt.Println("COMMANDS:")
	fmt.Println("    receive    Display public key or receive encrypted credentials")
	fmt.Println("    send       Send encrypted credentials (interactive)")
	fmt.Println("    keygen     Generate RSA key pair")
	fmt.Println("    help       Show this help message")
	fmt.Println()
	fmt.Println("SEND OPTIONS:")
	fmt.Println("    -type=text    Send text credentials (default)")
	fmt.Println("    -type=file    Send file credentials")
	fmt.Println()
	fmt.Println("KEYGEN OPTIONS:")
	fmt.Println("    -f, --force   Force generate new key pair")
	fmt.Println()
	fmt.Println("EXAMPLES:")
	fmt.Println("    # Generate key pair")
	fmt.Println("    cred-share keygen")
	fmt.Println()
	fmt.Println("    # Receive credentials (interactive)")
	fmt.Println("    cred-share receive")
	fmt.Println()
	fmt.Println("    # Send text credentials (interactive)")
	fmt.Println("    cred-share send -type=text")
	fmt.Println()
	fmt.Println("    # Send file (interactive)")
	fmt.Println("    cred-share send -type=file")
	fmt.Println()
	fmt.Println("    # Receive credentials")
	fmt.Println("    cred-share receive <encrypted_data>")
}

func getCredShareDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("Error getting home directory: %v\n", err)
		os.Exit(1)
	}
	return filepath.Join(home, credShareDir)
}

func ensureCredShareDir() string {
	dir := getCredShareDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		fmt.Printf("Error creating cred-share directory: %v\n", err)
		os.Exit(1)
	}
	return dir
}

func keyExists() bool {
	dir := getCredShareDir()
	publicKeyPath := filepath.Join(dir, publicKeyFile)
	privateKeyPath := filepath.Join(dir, privateKeyFile)
	
	if _, err := os.Stat(publicKeyPath); os.IsNotExist(err) {
		return false
	}
	if _, err := os.Stat(privateKeyPath); os.IsNotExist(err) {
		return false
	}
	
	return true
}

func generateKeyPair(force bool) {
	if !force && keyExists() {
		fmt.Println("Key pair already exists. Use --force to generate new keys.")
		return
	}

	dir := ensureCredShareDir()
	
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		fmt.Printf("Error generating private key: %v\n", err)
		os.Exit(1)
	}

	privateKeyBytes := x509.MarshalPKCS1PrivateKey(privateKey)
	privateKeyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: privateKeyBytes,
	})

	privateKeyPath := filepath.Join(dir, privateKeyFile)
	if err := ioutil.WriteFile(privateKeyPath, privateKeyPEM, 0600); err != nil {
		fmt.Printf("Error saving private key: %v\n", err)
		os.Exit(1)
	}

	publicKeyBytes := x509.MarshalPKCS1PublicKey(&privateKey.PublicKey)
	publicKeyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PUBLIC KEY",
		Bytes: publicKeyBytes,
	})

	publicKeyPath := filepath.Join(dir, publicKeyFile)
	if err := ioutil.WriteFile(publicKeyPath, publicKeyPEM, 0644); err != nil {
		fmt.Printf("Error saving public key: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Key pair generated successfully!")
	fmt.Printf("Private key: %s\n", privateKeyPath)
	fmt.Printf("Public key: %s\n", publicKeyPath)
}

func getPublicKey() string {
	dir := getCredShareDir()
	publicKeyPath := filepath.Join(dir, publicKeyFile)
	
	if _, err := os.Stat(publicKeyPath); os.IsNotExist(err) {
		fmt.Println("Public key not found. Generating new key pair...")
		generateKeyPair(false)
	}
	
	publicKeyBytes, err := ioutil.ReadFile(publicKeyPath)
	if err != nil {
		fmt.Printf("Error reading public key: %v\n", err)
		os.Exit(1)
	}
	
	return base64.StdEncoding.EncodeToString(publicKeyBytes)
}

func getPrivateKey() *rsa.PrivateKey {
	dir := getCredShareDir()
	privateKeyPath := filepath.Join(dir, privateKeyFile)
	
	privateKeyBytes, err := ioutil.ReadFile(privateKeyPath)
	if err != nil {
		fmt.Printf("Error reading private key: %v\n", err)
		os.Exit(1)
	}
	
	block, _ := pem.Decode(privateKeyBytes)
	if block == nil {
		fmt.Println("Failed to decode PEM block")
		os.Exit(1)
	}
	
	privateKey, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		fmt.Printf("Error parsing private key: %v\n", err)
		os.Exit(1)
	}
	
	return privateKey
}

func encryptWithPublicKey(publicKey *rsa.PublicKey, data []byte) ([]byte, error) {
	hash := sha256.New()
	return rsa.EncryptOAEP(hash, rand.Reader, publicKey, data, nil)
}

func decryptWithPrivateKey(privateKey *rsa.PrivateKey, ciphertext []byte) ([]byte, error) {
	hash := sha256.New()
	return rsa.DecryptOAEP(hash, rand.Reader, privateKey, ciphertext, nil)
}

func handleKeygen() {
	forcePtr := flag.Bool("f", false, "Force generate new key pair")
	flag.BoolVar(forcePtr, "force", false, "Force generate new key pair")
	flag.Parse()
	
	generateKeyPair(*forcePtr)
}

func handleReceive() {
	if len(os.Args) > 2 {
		// Second phase: decrypt credentials
		encryptedDataB64 := os.Args[2]
		
		// Decode base64 encrypted data
		encryptedDataJSON, err := base64.StdEncoding.DecodeString(encryptedDataB64)
		if err != nil {
			fmt.Printf("Error decoding encrypted data: %v\n", err)
			os.Exit(1)
		}
		
		// Parse JSON structure
		var encryptedDataStruct EncryptedData
		err = json.Unmarshal(encryptedDataJSON, &encryptedDataStruct)
		if err != nil {
			fmt.Printf("Error parsing encrypted data structure: %v\n", err)
			os.Exit(1)
		}
		
		// Decode actual encrypted content
		encryptedContent, err := base64.StdEncoding.DecodeString(encryptedDataStruct.EncryptedData)
		if err != nil {
			fmt.Printf("Error decoding encrypted content: %v\n", err)
			os.Exit(1)
		}
		
		privateKey := getPrivateKey()
		
		// Decrypt content
		decryptedData, err := decryptWithPrivateKey(privateKey, encryptedContent)
		if err != nil {
			fmt.Printf("Error decrypting data: %v\n", err)
			os.Exit(1)
		}
		
		// Handle based on metadata type
		switch encryptedDataStruct.Metadata.Type {
		case "text":
			fmt.Println("Decrypted credentials:")
			fmt.Println(string(decryptedData))
		case "file":
			fmt.Print("Enter file path to save (or press Enter for default name): ")
			var filePath string
			fmt.Scanln(&filePath)
			
			if filePath == "" {
				filePath = encryptedDataStruct.Metadata.Name
				if filePath == "" {
					filePath = "received_file"
				}
			}
			
			err = ioutil.WriteFile(filePath, decryptedData, 0644)
			if err != nil {
				fmt.Printf("Error saving file: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("File saved to: %s\n", filePath)
		default:
			fmt.Printf("Unknown data type: %s\n", encryptedDataStruct.Metadata.Type)
			os.Exit(1)
		}
	} else {
		// First phase: display public key only and stay interactive
		if !keyExists() {
			fmt.Println("No key pair found. Generating new key pair...")
			generateKeyPair(false)
		}
		
		publicKey := getPublicKey()
		fmt.Println(publicKey)
		
		fmt.Print("Enter encrypted text received from sender: ")
		var encryptedDataB64 string
		fmt.Scanln(&encryptedDataB64)
		
		if encryptedDataB64 != "" {
			// Parse single-line compact format
			parts := strings.Split(encryptedDataB64, ",")
			if len(parts) != 2 {
				fmt.Println("Error: Invalid format. Expected t:type,d:encrypted_data")
				os.Exit(1)
			}
			
			// Extract type
			typePart := strings.TrimSpace(parts[0])
			if !strings.HasPrefix(typePart, "t:") {
				fmt.Println("Error: Invalid format. Expected t:type")
				os.Exit(1)
			}
			dataType := strings.TrimSpace(strings.TrimPrefix(typePart, "t:"))
			
			// Extract encrypted data
			dataPart := strings.TrimSpace(parts[1])
			if !strings.HasPrefix(dataPart, "d:") {
				fmt.Println("Error: Invalid format. Expected d:encrypted_data")
				os.Exit(1)
			}
			encryptedData := strings.TrimSpace(strings.TrimPrefix(dataPart, "d:"))
			
			// Decode encrypted data
			encryptedContent, err := base64.StdEncoding.DecodeString(encryptedData)
			if err != nil {
				fmt.Printf("Error decoding encrypted content: %v\n", err)
				os.Exit(1)
			}
			
			privateKey := getPrivateKey()
			
			// Decrypt content
			decryptedData, err := decryptWithPrivateKey(privateKey, encryptedContent)
			if err != nil {
				fmt.Printf("Error decrypting data: %v\n", err)
				os.Exit(1)
			}
			
			// Handle based on data type
			switch dataType {
			case "t":
				fmt.Println("Decrypted credentials:")
				fmt.Println(string(decryptedData))
			case "f":
				fmt.Print("Enter file path to save (or press Enter for default name): ")
				var filePath string
				fmt.Scanln(&filePath)
				
				if filePath == "" {
					filePath = "received_file"
				}
				
				err = ioutil.WriteFile(filePath, decryptedData, 0644)
				if err != nil {
					fmt.Printf("Error saving file: %v\n", err)
					os.Exit(1)
				}
				fmt.Printf("File saved to: %s\n", filePath)
			default:
				fmt.Printf("Unknown data type: %s\n", dataType)
				os.Exit(1)
			}
		}
	}
}

func handleSend(typeValue string) {
	if typeValue != "text" && typeValue != "file" {
		fmt.Println("Error: type must be 'text' or 'file'")
		os.Exit(1)
	}
	
	fmt.Print("Enter receiver's public key (base64 encoded): ")
	var publicKeyB64 string
	fmt.Scanln(&publicKeyB64)
	
	if publicKeyB64 == "" {
		fmt.Println("Error: public key is required")
		os.Exit(1)
	}
	
	publicKeyBytes, err := base64.StdEncoding.DecodeString(publicKeyB64)
	if err != nil {
		fmt.Printf("Error decoding public key: %v\n", err)
		os.Exit(1)
	}
	
	block, _ := pem.Decode(publicKeyBytes)
	if block == nil {
		fmt.Println("Failed to decode PEM block from public key")
		os.Exit(1)
	}
	
	publicKey, err := x509.ParsePKCS1PublicKey(block.Bytes)
	if err != nil {
		fmt.Printf("Error parsing public key: %v\n", err)
		os.Exit(1)
	}
	
	var dataToSend []byte
	var metadata Metadata
	
	metadata.Type = typeValue
	
	if typeValue == "file" {
		fmt.Print("Enter file path to send: ")
		var filePath string
		fmt.Scanln(&filePath)
		
		if filePath == "" {
			fmt.Println("Error: file path is required for file type")
			os.Exit(1)
		}
		
		dataToSend, err = ioutil.ReadFile(filePath)
		if err != nil {
			fmt.Printf("Error reading file: %v\n", err)
			os.Exit(1)
		}
		
		// Extract filename from path
		metadata.Name = filepath.Base(filePath)
		fmt.Printf("File loaded: %s\n", filePath)
	} else {
		fmt.Print("Enter credentials to encrypt: ")
		var credentials string
		fmt.Scanln(&credentials)
		dataToSend = []byte(credentials)
	}
	
	// Encrypt the data
	encryptedData, err := encryptWithPublicKey(publicKey, dataToSend)
	if err != nil {
		fmt.Printf("Error encrypting data: %v\n", err)
		os.Exit(1)
	}
	
	// Create compact format output on single line
	typeCode := "t"
	if typeValue == "file" {
		typeCode = "f"
	}
	
	fmt.Printf("t:%s,d:%s\n", typeCode, base64.StdEncoding.EncodeToString(encryptedData))
}