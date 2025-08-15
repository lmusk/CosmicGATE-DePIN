import logging
import time
import grpc

from enroll.puzzle import solve_puzzle

from config_utils.config import Config, save_config

from grpc_gen.protoFile_pb2_grpc import EnrollServiceStub

from grpc_gen.protoFile_pb2 import GetSaltRequest, EnrollRequest

from helpers.secure_storage import SecureStorage


def generate_csr():
    return b"dsfadkln39jefnksd", b"adfljdafjklaldjflkjl"  # Placeholder for actual CSR generation

class EnrollmentClient:
    """
    Python version of your Go enrollment code, wrapped in a class.
    """

    def __init__(self, director_addr: str, model_name: str, wallet: str):
        self.director_addr = director_addr
        self.model_name = model_name
        self.wallet = wallet

    def enroll(self) -> None:
        logging.info("Starting enrollment process...")
        if not self.wallet:
            raise ValueError("WALLET is required but empty")
        if not self.model_name:
            raise ValueError("MODEL is required but empty")

        channel = grpc.insecure_channel(self.director_addr)
        client = EnrollServiceStub(channel)

        try:
            # your proto might differ; adjust the request if needed
            salt_resp = client.GetSalt(GetSaltRequest())
        except grpc.RpcError as e:
            raise RuntimeError(f"GetSalt error: {e}")

        salt = salt_resp.salt
        difficulty = salt_resp.difficulty
        print(f"[Node] Received salt={salt.hex()}, difficulty={difficulty}")

        # 3) Solve puzzle
        start = time.time()
        nonce = solve_puzzle(salt, difficulty)
        elapsed = time.time() - start
        print(f"[Node] Found nonce={nonce} after {elapsed:.4f}s")

        csr, priv_key = generate_csr()

        try:
            jwt_token = SecureStorage.get_token()
            enroll_resp = client.Enroll(EnrollRequest(
                salt=salt,
                nonce=nonce,
                csr=csr,
                wallet_address=self.wallet,
                model_name=self.model_name,
            ),
            metadata=[("authorization", f"Bearer {jwt_token}")])
        except grpc.RpcError as e:
            raise RuntimeError(f"Enroll error: {e}")

        cfg = Config(node_name=enroll_resp.node_name, wallet=self.wallet)
        save_config(self.model_name, cfg)
        logging.info("Enrollment successful!")
        print(f"[Node] Enrollment success! Received certificate: {enroll_resp.certificate}")