#!/usr/bin/env bash

# =====================================
# Configuration
# =====================================

CA_KEY="./ca.key"          # Your CA private key (ECDSA)
CA_CERT="./ca.crt"         # Your CA certificate
NODE_NAME="$1"             # Common Name (CN) for the node
OUTPUT_DIR="./"
DAYS_VALID=3650            # Validity of node cert in days
SAN_CONFIG="./san.cnf"     # SAN configuration file

KEY_FILE="${OUTPUT_DIR}/key.pem"
CSR_FILE="${OUTPUT_DIR}/cert.csr"
CERT_FILE="${OUTPUT_DIR}/cert.pem"

# =====================================
# Check input
# =====================================

if [[ -z "$NODE_NAME" ]]; then
  echo "Usage: $0 <node-name>"
  exit 1
fi

if [[ ! -f "$SAN_CONFIG" ]]; then
  echo "SAN config file not found: $SAN_CONFIG"
  exit 1
fi

# =====================================
# Step 1: Create CA only if it doesn't exist
# =====================================

if [[ ! -f "$CA_KEY" || ! -f "$CA_CERT" ]]; then
  echo "[*] Creating CA key and certificate..."
  openssl ecparam -genkey -name prime256v1 -noout -out "$CA_KEY"
  openssl req -x509 -new -nodes -key "$CA_KEY" -sha256 -days "$DAYS_VALID" \
    -out "$CA_CERT" -subj "/CN=DirectorCA"
  echo "[✓] CA created: $CA_CERT"
else
  echo "[✓] Using existing CA: $CA_CERT"
fi

# =====================================
# Step 2: Generate node key and CSR
# =====================================

echo "[*] Generating key for node: $NODE_NAME"
openssl ecparam -genkey -name prime256v1 -noout -out "$KEY_FILE"

echo "[*] Creating CSR..."
openssl req -new -key "$KEY_FILE" -out "$CSR_FILE" -subj "/CN=${NODE_NAME}"

# =====================================
# Step 3: Sign the CSR with CA using SAN config
# =====================================

echo "[*] Signing CSR with CA using SAN config from ${SAN_CONFIG}..."
openssl x509 -req -in "$CSR_FILE" \
  -CA "$CA_CERT" -CAkey "$CA_KEY" -CAcreateserial \
  -out "$CERT_FILE" -days "$DAYS_VALID" -sha256 -extfile "$SAN_CONFIG" -extensions v3_req

echo "[✓] Node certificate generated:"
echo "    - Private key: ${KEY_FILE}"
echo "    - Certificate: ${CERT_FILE}"
echo "    - CSR: ${CSR_FILE}"

# =====================================
# Step 4: Verify cert against CA
# =====================================

echo "[*] Verifying certificate..."
openssl verify -CAfile "$CA_CERT" "$CERT_FILE"