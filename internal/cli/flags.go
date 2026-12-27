package cli

import "flag"

// The flags of each command, defined once: the command parses them, and
// Tab completion (completion.go) offers the same names and descriptions.

func keygenFlags(fs *flag.FlagSet) (force, pq, showFP *bool) {
	force = new(bool)
	fs.BoolVar(force, "f", false, "replace the existing key pair")
	fs.BoolVar(force, "force", false, "replace the existing key pair")
	pq = fs.Bool("pq", false, "make a post-quantum key (age1pq1..., 1,959 characters to share)")
	showFP = fs.Bool("fingerprint", false, "also show the key's fingerprint, to compare with the other person on a call")
	return force, pq, showFP
}

type receiveOptions struct {
	output                    *string
	printIt, once, pq, showFP *bool
}

func receiveFlags(fs *flag.FlagSet) receiveOptions {
	return receiveOptions{
		output:  fs.String("o", "", "where to save what's received, a text secret or a file (default for a file: the sender's file name, in the current directory)"),
		printIt: fs.Bool("print", false, "print a text secret even when output goes to a program, such as an AI agent"),
		once:    fs.Bool("once", false, "make a one-time key: it opens one message, then is deleted"),
		pq:      fs.Bool("pq", false, "with --once, make the one-time key post-quantum (age1pq1..., 1,959 characters to share)"),
		showFP:  fs.Bool("fingerprint", false, "also show the key's fingerprint, to compare with the other person on a call"),
	}
}

type sendOptions struct {
	kind, file, to, save, template *string
	acceptNew, showFP              *bool
}

func sendFlags(fs *flag.FlagSet) sendOptions {
	return sendOptions{
		kind:      fs.String("type", "", "what to send: text or file (default text, or file when -file is given)"),
		file:      fs.String("file", "", "path of the file to send (implies -type=file)"),
		to:        fs.String("to", "", "the receiver's public key (age1...), a saved contact's name, or gh:USER or gl:USER for the SSH keys they publish on GitHub or GitLab; prompted for when omitted"),
		save:      fs.String("save", "", "save the receiver's key under this name, to send with -to NAME next time"),
		acceptNew: fs.Bool("accept-new-keys", false, "use the keys a store such as GitHub publishes even if they changed since last time"),
		showFP:    fs.Bool("fingerprint", false, "also show the key's fingerprint, to compare with the other person on a call"),
		template:  fs.String("template", "", "ask for the fields of a common secret: "+templateNames()+" (see cred-share templates)"),
	}
}

func runFlags(fs *flag.FlagSet) (env, fileEnv *string) {
	env = fs.String("env", "", "put a text secret in this environment variable")
	fileEnv = fs.String("file-env", "", "save the secret to a temporary file and put its path in this environment variable")
	return env, fileEnv
}
