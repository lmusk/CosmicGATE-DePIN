# puzzle_logic.py (could be in the same file or separate)
PUZZLE_ITERATIONS = 1000
LCG_A = 22695477
LCG_C = 1
MOD_MASK = 0xffffffff

def compute_puzzle_value(salt: bytes, nonce: int) -> int:
    """
    Mimics computePuzzleValue(salt, nonce) in Go.
    salt is a bytes array; we interpret it as a 64-bit integer, XOR with nonce,
    then run LCG for PUZZLE_ITERATIONS times.
    """
    salt_val = bytes_to_uint64(salt)
    val = salt_val ^ nonce
    for _ in range(PUZZLE_ITERATIONS):
        val = (val * LCG_A + LCG_C) & MOD_MASK
    return val & 0xffffffff

def solve_puzzle(salt: bytes, difficulty: int) -> int:
    """
    Tries sequential nonces until puzzle's trailing bits are zero.
    difficulty is number of trailing bits that must be zero.
    """
    mask = (1 << difficulty) - 1
    nonce = 0
    while True:
        val = compute_puzzle_value(salt, nonce)
        if (val & mask) == 0:
            return nonce
        nonce += 1

def bytes_to_uint64(b: bytes) -> int:
    """
    Convert up to 8 bytes into a uint64, big-endian style.
    (Equivalent to shifting in Go code.)
    """
    out = 0
    for bb in b:
        out = (out << 8) | bb
    return out