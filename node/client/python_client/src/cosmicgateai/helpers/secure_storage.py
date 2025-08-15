import logging

import keyring
from typing import Optional

from config_utils.config import delete_all


class SecureStorage:
    """
    SecureStorage provides a simple interface to store, retrieve,
    and delete the Magic DID token using the OS keyring.
    """

    # Service and user identifiers for keyring
    SERVICE_NAME = "CosmicGATE CommunityNet"
    TOKEN_KEY = "jwt_token"

    @classmethod
    def save_token(cls, token: str) -> None:
        """
        Store the DID token in the OS keyring.

        :param token: The DID token to save.
        """
        logging.info("[SecureStorage] Saving token to keyring...")
        try:
            delete_all()
            keyring.set_password(cls.SERVICE_NAME, cls.TOKEN_KEY, token)
        except Exception as e:
            print("[SecureStorage] Error saving token to keyring:", e)
            pass

    @classmethod
    def get_token(cls) -> Optional[str]:
        """
        Retrieve the DID token from the OS keyring.

        :return: The stored DID token, or None if not present.
        """
        return keyring.get_password(cls.SERVICE_NAME, cls.TOKEN_KEY)

    @classmethod
    def delete_token(cls) -> None:
        """
        Remove the stored DID token from the OS keyring.
        """
        try:
            delete_all()
            keyring.delete_password(cls.SERVICE_NAME, cls.TOKEN_KEY)
        except Exception as e:
            print("[SecureStorage] Delete key error:", e)
            pass