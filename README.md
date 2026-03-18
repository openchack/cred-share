# cred-share

Are you concerned about sharing your credentials with someone via chat or email? Credshare is here to help you share your credentials securely. We do not have a server to store your credentials.

You still need to share something via email or chat, but Credshare makes it secure.


cred-share is interactive cli tool which accepts following args
1. receive
2. send
    1. -type=text: send text credentials
    2. -type=file: (default) send file credentials
3. keygen
   1. -f, --force: force generate new key pair
4. help (also displays when no arguments are provided)

Basic Workflow:
1. receiver: cred-share receive - prints base64 encoded  public key stored in ~/.cred-share/public_key (if not present, generates new key pair), then waits for the sender to share the encrypted credentials
2. receiver: shares the public key with the sender via email or chat
3. sender: cred-share send - This command accepts the encoded public key as input, then asks for the credentials to be encrypted and sent, then it adds additional metadata (here type=text) to the credentials and returns the encrypted credentials
4. sender: shares the encrypted credentials with the receiver via email or chat
5. receiver: cred-share receive - This command accepts the encrypted credentials as input, based on the metadata (here type=text) it decrypts the credentials and returns the decrypted credentials

File Workflow:
1. receiver: cred-share receive - prints base64 encoded  public key stored in ~/.cred-share/public_key (if not present, generates new key pair), then waits for the sender to share the encrypted credentials
2. receiver: shares the public key with the sender via email or chat
3. sender: cred-share send - This command accepts the encoded public key as input, then asks for file path to be encrypted and sent, then returns the encrypted credentials
4. sender: shares the encrypted credentials with the receiver via email or chat
5. receiver: cred-share receive - This command accepts the encrypted credentials as input, based on the metadata (here type=file) it decrypts the credentials and asks where to store the file

