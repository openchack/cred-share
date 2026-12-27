package cli

import flag "github.com/spf13/pflag"

// The flags of each command, defined once: the command parses them, its
// --help lists them, and Tab completion (completion.go) offers the same
// names and descriptions. Long flags take two dashes; the common ones also
// have a one-letter form. Flags hidden here are kept for old scripts, and
// so are their single-dash spellings (-to, -file): see parseFlags.

func keygenFlags(fs *flag.FlagSet) (force, pq, showFP *bool) {
	force = fs.BoolP("force", "f", false, "replace the existing key pair")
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
		output:  fs.StringP("output", "o", "", "where to save what's received, a text secret or a file (default for a file: the sender's file name, in the current directory)"),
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
	o := sendOptions{
		file:      fs.StringP("file", "f", "", "path of a file to send, instead of a text secret"),
		template:  fs.StringP("template", "t", "", "ask for the fields of a common secret: "+templateNames()+" (see cred-share templates)"),
		save:      fs.String("save", "", "save the receiver's key under this name, to send with cred-share send NAME next time"),
		acceptNew: fs.Bool("accept-new-keys", false, "use the keys a store such as GitHub publishes even if they changed since last time"),
		showFP:    fs.Bool("fingerprint", false, "also show the key's fingerprint, to compare with the other person on a call"),
		to:        fs.String("to", "", "the receiver, instead of as the argument"),
		kind:      fs.String("type", "", "what to send: text or file"),
	}
	_ = fs.MarkHidden("to")   // the receiver is the argument now
	_ = fs.MarkHidden("type") // --file says it's a file
	return o
}

func runFlags(fs *flag.FlagSet) (env, fileEnv *string) {
	env = fs.StringP("env", "e", "", "put a text secret in this environment variable")
	fileEnv = fs.String("file-env", "", "save the secret to a temporary file and put its path in this environment variable")
	return env, fileEnv
}

func contactsFlags(fs *flag.FlagSet) (force, acceptNew *bool) {
	force = fs.Bool("force", false, "with add, replace the key of a contact already saved under NAME")
	acceptNew = fs.Bool("accept-new-keys", false, "with add, use the keys a store such as GitHub publishes even if they changed since last time")
	return force, acceptNew
}
