import logging
from solana.rpc.api import Client
from typing import Optional

# Re-use the same queue object you already pass around
from helpers.queues import ui_update_queue

from solders.rpc.responses import GetVersionResp

DEVNET_RPC = "https://api.devnet.solana.com"   # pick any public endpoint


def _health_check(client: Client) -> Optional[GetVersionResp]:
    """
    Perform a cheap RPC call that will fail quickly if the
    URL is wrong or the cluster is down.
    """
    try:
        # get_version() is only ~1 RTT and doesn’t require an account
        return client.get_version()
    except Exception as exc:
        logging.warning("[Solana] health-check failed: %s", exc)
        return None



def init_solana_client(rpc_url: str = DEVNET_RPC):
    # older solana-py
    client = Client(rpc_url)        # ← no timeout kwarg
    ping   = client.is_connected()  # lightweight “ping” RPC
    if ping:
        logging.info("[Solana] ✅ connected")
        ui_update_queue.put(("solana_ready", None))
        return client
    else:
        ui_update_queue.put(("solana_error", f"RPC {rpc_url} unreachable"))
        logging.error("[Solana] Could not reach RPC %s", rpc_url)

    return None