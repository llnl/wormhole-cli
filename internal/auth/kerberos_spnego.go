package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jcmturner/gokrb5/v8/client"
	"github.com/jcmturner/gokrb5/v8/config"
	"github.com/jcmturner/gokrb5/v8/credentials"
	"github.com/jcmturner/gokrb5/v8/krberror"
	"github.com/jcmturner/gokrb5/v8/spnego"
)

const defaultKrb5Config = "/etc/krb5.conf"

// spnegoToken returns the base64 SPNEGO token to send for spn, using the
// user's existing Kerberos ticket.
func (k *Kerberos) spnegoToken(_ context.Context, spn string) (string, error) {
	if err := checkSPN(spn); err != nil {
		return "", err
	}

	cfgPath := krb5ConfigPath(k.Krb5Config)

	cfg, err := loadKrb5Config(cfgPath)
	if err != nil {
		return "", err
	}

	path, err := envFileCCache()
	if err != nil {
		return "", err
	}

	cc, err := credentials.LoadCCache(path)
	if err != nil {
		// gokrb5's error already names the file.
		return "", fmt.Errorf("%w: read ticket cache: %w (run kinit)", ErrNoCredentials, err)
	}

	cl, err := client.NewFromCCache(cc, cfg, client.DisablePAFXFAST(true))
	if err != nil {
		return "", fmt.Errorf("%w: %w (run kinit)", ErrNoCredentials, err)
	}
	defer cl.Destroy()

	s := spnego.SPNEGOClient(cl, spn)
	if err := s.AcquireCred(); err != nil {
		return "", fmt.Errorf("%w: %w", ErrNoCredentials, err)
	}

	st, err := s.InitSecContext()
	if err != nil {
		if kdcErr := unreachableKDC(err, cl.Credentials.Realm(), cfgPath); kdcErr != nil {
			return "", kdcErr
		}

		return "", fmt.Errorf("get service ticket for %s: %w", spn, err)
	}

	b, err := st.Marshal()
	if err != nil {
		return "", fmt.Errorf("encode SPNEGO token: %w", err)
	}

	return base64.StdEncoding.EncodeToString(b), nil
}

// unreachableKDC returns a plain-language error if err means no KDC could be
// reached; otherwise nil. gokrb5's own text (every UDP and TCP attempt) is
// left out: kinit or kvno with the same krb5.conf shows the network detail.
func unreachableKDC(err error, realm, krb5Config string) error {
	kerr, ok := errors.AsType[krberror.Krberror](err)
	if !ok || kerr.RootCause != krberror.NetworkingError {
		return nil
	}

	return fmt.Errorf("%w for realm %s; check the kdc entries in %s and your network connection",
		ErrKDCUnreachable, realm, krb5Config)
}

// checkSPN accepts only "service/host", e.g. HTTP/tokens.example.com. gokrb5
// always works out the service's realm itself ([domain_realm] in krb5.conf,
// else the realm of the user's ticket), so a realm in the SPN would be
// ignored; reject it rather than pretend it's used.
func checkSPN(spn string) error {
	service, host, ok := strings.Cut(spn, "/")
	if !ok || service == "" || host == "" || strings.ContainsAny(host, "/@") {
		return fmt.Errorf("invalid Kerberos service principal %q: "+
			"want HTTP/host, without @REALM (the realm comes from krb5.conf)", spn)
	}

	return nil
}

// krb5ConfigPath picks the krb5.conf to use: the krb5-config setting, else
// KRB5_CONFIG (first file of a colon-separated list), else /etc/krb5.conf.
func krb5ConfigPath(setting string) string {
	if setting != "" {
		return setting
	}

	if env := os.Getenv("KRB5_CONFIG"); env != "" {
		path, _, _ := strings.Cut(env, ":")

		return path
	}

	return defaultKrb5Config
}

// loadKrb5Config reads a krb5.conf. gokrb5 doesn't follow include/includedir
// directives.
func loadKrb5Config(path string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return nil, fmt.Errorf("load Kerberos config %s: %w", path, err)
	}

	return cfg, nil
}

// envFileCCache finds the user's ticket cache the way kinit does: KRB5CCNAME,
// else /tmp/krb5cc_<uid>. Only FILE caches can be read; KEYRING, KCM and
// macOS API caches are reported with the command that makes a FILE one.
func envFileCCache() (string, error) {
	name := os.Getenv("KRB5CCNAME")
	if name == "" {
		name = fmt.Sprintf("FILE:/tmp/krb5cc_%d", os.Getuid())
	}

	kind, path, found := strings.Cut(name, ":")
	if !found {
		return name, nil // a bare path is a FILE cache
	}

	if kind != "FILE" {
		return "", fmt.Errorf("%w: ticket cache %s isn't a file; run "+
			"`export KRB5CCNAME=FILE:/tmp/krb5cc_$(id -u)_wh` and then `kinit`",
			ErrNoCredentials, name)
	}

	return path, nil
}
