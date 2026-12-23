package demo

import (
	"log"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
)

// seedSigner says what the seed signs with, because a server with another key or address cannot
// check it. It is nil without a key: keys that cannot sign would refuse every Passport.
func seedSigner(keys *signing.Keys) org.Signer {
	switch {
	case !keys.CanSign():
		log.Print("seed: no key to sign with: the demo Passports are issued without a signature")
		return nil
	case !keys.IsTest():
		// A signature cannot be taken back, and nothing in a demo Passport is true.
		log.Print("seed: a live key never signs demo Passports: they are issued without a signature")
		return nil
	}
	log.Printf("seed: new demo Passports are signed with %s: only a server with this key and address can check them", keys.Name())
	return keys
}
