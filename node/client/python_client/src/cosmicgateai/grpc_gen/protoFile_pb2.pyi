from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from typing import ClassVar as _ClassVar, Optional as _Optional

DESCRIPTOR: _descriptor.FileDescriptor

class RegisterRequest(_message.Message):
    __slots__ = ("did_token", "address")
    DID_TOKEN_FIELD_NUMBER: _ClassVar[int]
    ADDRESS_FIELD_NUMBER: _ClassVar[int]
    did_token: str
    address: str
    def __init__(self, did_token: _Optional[str] = ..., address: _Optional[str] = ...) -> None: ...

class RegisterResponse(_message.Message):
    __slots__ = ("success", "jwt", "public_address")
    SUCCESS_FIELD_NUMBER: _ClassVar[int]
    JWT_FIELD_NUMBER: _ClassVar[int]
    PUBLIC_ADDRESS_FIELD_NUMBER: _ClassVar[int]
    success: bool
    jwt: str
    public_address: str
    def __init__(self, success: bool = ..., jwt: _Optional[str] = ..., public_address: _Optional[str] = ...) -> None: ...

class PushJobRequest(_message.Message):
    __slots__ = ("job_id", "workflow_json")
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    WORKFLOW_JSON_FIELD_NUMBER: _ClassVar[int]
    job_id: str
    workflow_json: str
    def __init__(self, job_id: _Optional[str] = ..., workflow_json: _Optional[str] = ...) -> None: ...

class PushJobResponse(_message.Message):
    __slots__ = ("accepted", "message")
    ACCEPTED_FIELD_NUMBER: _ClassVar[int]
    MESSAGE_FIELD_NUMBER: _ClassVar[int]
    accepted: bool
    message: str
    def __init__(self, accepted: bool = ..., message: _Optional[str] = ...) -> None: ...

class GenerateRequest(_message.Message):
    __slots__ = ("job_id", "workflow_json")
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    WORKFLOW_JSON_FIELD_NUMBER: _ClassVar[int]
    job_id: str
    workflow_json: str
    def __init__(self, job_id: _Optional[str] = ..., workflow_json: _Optional[str] = ...) -> None: ...

class GenerateResponse(_message.Message):
    __slots__ = ("started", "message")
    STARTED_FIELD_NUMBER: _ClassVar[int]
    MESSAGE_FIELD_NUMBER: _ClassVar[int]
    started: bool
    message: str
    def __init__(self, started: bool = ..., message: _Optional[str] = ...) -> None: ...

class StatusJobRequest(_message.Message):
    __slots__ = ("job_id",)
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    job_id: str
    def __init__(self, job_id: _Optional[str] = ...) -> None: ...

class StatusJobResponse(_message.Message):
    __slots__ = ("status", "progress", "error_message")
    STATUS_FIELD_NUMBER: _ClassVar[int]
    PROGRESS_FIELD_NUMBER: _ClassVar[int]
    ERROR_MESSAGE_FIELD_NUMBER: _ClassVar[int]
    status: str
    progress: float
    error_message: str
    def __init__(self, status: _Optional[str] = ..., progress: _Optional[float] = ..., error_message: _Optional[str] = ...) -> None: ...

class CancelJobRequest(_message.Message):
    __slots__ = ("job_id",)
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    job_id: str
    def __init__(self, job_id: _Optional[str] = ...) -> None: ...

class CancelJobResponse(_message.Message):
    __slots__ = ("canceled", "message")
    CANCELED_FIELD_NUMBER: _ClassVar[int]
    MESSAGE_FIELD_NUMBER: _ClassVar[int]
    canceled: bool
    message: str
    def __init__(self, canceled: bool = ..., message: _Optional[str] = ...) -> None: ...

class GetSaltRequest(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetSaltResponse(_message.Message):
    __slots__ = ("salt", "difficulty")
    SALT_FIELD_NUMBER: _ClassVar[int]
    DIFFICULTY_FIELD_NUMBER: _ClassVar[int]
    salt: bytes
    difficulty: int
    def __init__(self, salt: _Optional[bytes] = ..., difficulty: _Optional[int] = ...) -> None: ...

class EnrollRequest(_message.Message):
    __slots__ = ("salt", "nonce", "csr", "wallet_address", "model_name")
    SALT_FIELD_NUMBER: _ClassVar[int]
    NONCE_FIELD_NUMBER: _ClassVar[int]
    CSR_FIELD_NUMBER: _ClassVar[int]
    WALLET_ADDRESS_FIELD_NUMBER: _ClassVar[int]
    MODEL_NAME_FIELD_NUMBER: _ClassVar[int]
    salt: bytes
    nonce: int
    csr: bytes
    wallet_address: str
    model_name: str
    def __init__(self, salt: _Optional[bytes] = ..., nonce: _Optional[int] = ..., csr: _Optional[bytes] = ..., wallet_address: _Optional[str] = ..., model_name: _Optional[str] = ...) -> None: ...

class EnrollResponse(_message.Message):
    __slots__ = ("certificate", "node_name", "ca_cert")
    CERTIFICATE_FIELD_NUMBER: _ClassVar[int]
    NODE_NAME_FIELD_NUMBER: _ClassVar[int]
    CA_CERT_FIELD_NUMBER: _ClassVar[int]
    certificate: bytes
    node_name: str
    ca_cert: bytes
    def __init__(self, certificate: _Optional[bytes] = ..., node_name: _Optional[str] = ..., ca_cert: _Optional[bytes] = ...) -> None: ...

class NodeMessage(_message.Message):
    __slots__ = ("node_id", "status", "result", "heartbeat", "job_id", "total_pictures", "picture_index", "error_message")
    NODE_ID_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    RESULT_FIELD_NUMBER: _ClassVar[int]
    HEARTBEAT_FIELD_NUMBER: _ClassVar[int]
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    TOTAL_PICTURES_FIELD_NUMBER: _ClassVar[int]
    PICTURE_INDEX_FIELD_NUMBER: _ClassVar[int]
    ERROR_MESSAGE_FIELD_NUMBER: _ClassVar[int]
    node_id: str
    status: int
    result: bytes
    heartbeat: bool
    job_id: str
    total_pictures: int
    picture_index: int
    error_message: str
    def __init__(self, node_id: _Optional[str] = ..., status: _Optional[int] = ..., result: _Optional[bytes] = ..., heartbeat: bool = ..., job_id: _Optional[str] = ..., total_pictures: _Optional[int] = ..., picture_index: _Optional[int] = ..., error_message: _Optional[str] = ...) -> None: ...

class DirectorMessage(_message.Message):
    __slots__ = ("command", "job_id", "prompt_json", "message")
    COMMAND_FIELD_NUMBER: _ClassVar[int]
    JOB_ID_FIELD_NUMBER: _ClassVar[int]
    PROMPT_JSON_FIELD_NUMBER: _ClassVar[int]
    MESSAGE_FIELD_NUMBER: _ClassVar[int]
    command: str
    job_id: str
    prompt_json: bytes
    message: str
    def __init__(self, command: _Optional[str] = ..., job_id: _Optional[str] = ..., prompt_json: _Optional[bytes] = ..., message: _Optional[str] = ...) -> None: ...
