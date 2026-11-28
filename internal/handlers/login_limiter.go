package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// randomToken returns a hex-encoded random string. Used to stop browsers
// from offering autofill suggestions keyed off field names on the login
// form: each page render gets a fresh suffix on the email input's name
// attribute, so the saved-credential database has no stable key to
// suggest against.
func randomToken(byteLen int) string {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "0"
	}
	return hex.EncodeToString(b)
}

// LoginLimiter implements per-email + per-IP brute-force defense for
// the user login endpoint. Patterned after the check-in RateLimiter
// but counts FAILURES (not all attempts) so a flurry of legitimate
// logins from a shared family device doesn't trip the lockout. A
// successful login clears the counters for that email and IP.
//
// Two parallel counters guard two different threat models:
//
//   - per-(email, IP): targeted password guessing against one account.
//     Trips after PerEmailMax failures inside PerEmailWindow, locks
//     the (email, IP) tuple for LockoutWindow.
//
//   - per-IP: credential stuffing — many distinct emails tried from
//     one source. Trips after PerIPMax failures inside PerIPWindow,
//     locks the IP for LockoutWindow.
//
// In-memory only. A classgo restart drops all counters, which is fine —
// real attackers rotate IPs anyway, and we don't want a misconfigured
// lockout to survive a fix.
type LoginLimiter struct {
	mu          sync.Mutex
	emailFails  map[string][]time.Time // key = email + "\x00" + ip
	ipFails     map[string][]time.Time // key = ip
	emailLocked map[string]time.Time
	ipLocked    map[string]time.Time
	inFlight    map[string]*attemptLock // key = email + "\x00" + ip
	ipPending   map[string]int          // key = ip; attempts reserved and not yet ended
	ipFreed     *sync.Cond              // on mu; signalled when an attempt ends

	PerEmailMax    int
	PerEmailWindow time.Duration
	PerIPMax       int
	PerIPWindow    time.Duration
	LockoutWindow  time.Duration
}

// NewLoginLimiter returns a limiter pre-configured with the defaults
// chosen for classgo's open-to-web login: 5 wrong passwords against
// one account in 10 minutes triggers a 15-minute lockout; 50 failures
// from one IP across any number of accounts triggers the same. A
// background sweep clears expired records every 5 minutes so the
// process doesn't grow unbounded.
func NewLoginLimiter() *LoginLimiter {
	l := &LoginLimiter{
		emailFails:     make(map[string][]time.Time),
		ipFails:        make(map[string][]time.Time),
		emailLocked:    make(map[string]time.Time),
		ipLocked:       make(map[string]time.Time),
		inFlight:       make(map[string]*attemptLock),
		ipPending:      make(map[string]int),
		PerEmailMax:    5,
		PerEmailWindow: 10 * time.Minute,
		PerIPMax:       50,
		PerIPWindow:    10 * time.Minute,
		LockoutWindow:  15 * time.Minute,
	}
	l.ipFreed = sync.NewCond(&l.mu)
	go func() {
		for range time.Tick(5 * time.Minute) {
			l.cleanup()
		}
	}()
	return l
}

// attemptLock serializes the attempts on one (account, address) pair; refs
// counts the attempts holding or waiting for it.
type attemptLock struct {
	mu   sync.Mutex
	refs int
}

// LoginAttempt is one credential check reserved with Begin. Until it ends,
// no other attempt on the same (account, address) pair runs, so a burst of
// concurrent requests cannot all pass the lockout check before the first
// failure is recorded: each waits for the one before it to record its
// outcome. Record the outcome with Fail or Succeed, and always call End
// (deferred). All methods are nil-safe (no limiter configured).
type LoginAttempt struct {
	l         *LoginLimiter
	email, ip string
	lock      *attemptLock
	reserved  bool // holds one unit of the address's capacity
	recorded  bool
	ended     bool
}

// Begin reserves an attempt for (email, ip): it waits for any earlier
// attempt on the same pair to end, then checks the lockout. A positive
// duration means locked: the attempt is already ended and nil is returned.
//
// The attempt also reserves capacity on the address: the failures the
// address has recorded in PerIPWindow plus its attempts in flight never
// exceed PerIPMax. When the address is full, Begin waits for an attempt on
// it to end and then checks again, so concurrent attempts on different
// accounts from one address cannot pass the per-address bound before their
// failures are recorded.
func (l *LoginLimiter) Begin(email, ip string) (*LoginAttempt, time.Duration) {
	if l == nil {
		return nil, 0
	}
	key := emailIPKey(email, ip)
	l.mu.Lock()
	lk := l.inFlight[key]
	if lk == nil {
		lk = &attemptLock{}
		l.inFlight[key] = lk
	}
	lk.refs++
	l.mu.Unlock()

	lk.mu.Lock()
	att := &LoginAttempt{l: l, email: email, ip: ip, lock: lk}
	l.mu.Lock()
	for {
		if retry := l.lockedLocked(email, ip, time.Now()); retry > 0 {
			l.mu.Unlock()
			att.End()
			return nil, retry
		}
		if ip == "" || l.PerIPMax <= 0 {
			break
		}
		l.ipFails[ip] = pruneOlderThan(l.ipFails[ip], time.Now().Add(-l.PerIPWindow))
		if len(l.ipFails[ip])+l.ipPending[ip] < l.PerIPMax {
			break
		}
		l.ipFreed.Wait()
	}
	if ip != "" {
		l.ipPending[ip]++
		att.reserved = true
	}
	l.mu.Unlock()
	return att, 0
}

// Fail records a failed credential check for the attempt (once).
func (a *LoginAttempt) Fail() {
	if a == nil || a.recorded || a.ended {
		return
	}
	a.recorded = true
	a.l.RecordFailure(a.email, a.ip)
}

// Succeed records a good credential for the attempt (once).
func (a *LoginAttempt) Succeed() {
	if a == nil || a.recorded || a.ended {
		return
	}
	a.recorded = true
	a.l.RecordSuccess(a.email, a.ip)
}

// End releases the attempt's reservation; the next waiting attempt on the
// same pair then checks the lockout with this one's outcome recorded.
func (a *LoginAttempt) End() {
	if a == nil || a.ended {
		return
	}
	a.ended = true
	key := emailIPKey(a.email, a.ip)
	a.l.mu.Lock()
	if a.reserved {
		a.reserved = false
		if a.l.ipPending[a.ip]--; a.l.ipPending[a.ip] <= 0 {
			delete(a.l.ipPending, a.ip)
		}
		a.l.ipFreed.Broadcast()
	}
	a.lock.refs--
	if a.lock.refs == 0 {
		delete(a.l.inFlight, key)
	}
	a.l.mu.Unlock()
	a.lock.mu.Unlock()
}

// Check returns the remaining lockout duration when the caller is
// currently locked out; zero means "proceed". The longer of the
// per-(email, IP) and per-IP lockouts wins.
func (l *LoginLimiter) Check(email, ip string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lockedLocked(email, ip, time.Now())
}

// lockedLocked is Check with l.mu held.
func (l *LoginLimiter) lockedLocked(email, ip string, now time.Time) time.Duration {
	var worst time.Duration
	if until, ok := l.emailLocked[emailIPKey(email, ip)]; ok {
		if remaining := until.Sub(now); remaining > 0 {
			worst = remaining
		} else {
			delete(l.emailLocked, emailIPKey(email, ip))
		}
	}
	if until, ok := l.ipLocked[ip]; ok {
		if remaining := until.Sub(now); remaining > 0 && remaining > worst {
			worst = remaining
		} else if remaining <= 0 {
			delete(l.ipLocked, ip)
		}
	}
	return worst
}

// RecordFailure bumps both counters for a wrong-credentials attempt
// and flips the lockout flags when their thresholds are crossed.
func (l *LoginLimiter) RecordFailure(email, ip string) {
	if email == "" && ip == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()

	if email != "" {
		key := emailIPKey(email, ip)
		l.emailFails[key] = pruneAndAppend(l.emailFails[key], now, l.PerEmailWindow)
		if len(l.emailFails[key]) >= l.PerEmailMax {
			l.emailLocked[key] = now.Add(l.LockoutWindow)
			l.emailFails[key] = nil
		}
	}
	if ip != "" {
		l.ipFails[ip] = pruneAndAppend(l.ipFails[ip], now, l.PerIPWindow)
		if len(l.ipFails[ip]) >= l.PerIPMax {
			l.ipLocked[ip] = now.Add(l.LockoutWindow)
			l.ipFails[ip] = nil
		}
	}
}

// RecordSuccess clears the failure counters and any active lockout for
// the (email, IP) tuple so a legitimate login after a few typos
// doesn't get penalized. The per-IP counter is NOT cleared — one
// successful login from an IP doesn't absolve that IP of a stuffing
// attack across other accounts.
func (l *LoginLimiter) RecordSuccess(email, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := emailIPKey(email, ip)
	delete(l.emailFails, key)
	delete(l.emailLocked, key)
}

func (l *LoginLimiter) cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, ts := range l.emailFails {
		ts = pruneOlderThan(ts, now.Add(-l.PerEmailWindow))
		if len(ts) == 0 {
			delete(l.emailFails, k)
		} else {
			l.emailFails[k] = ts
		}
	}
	for k, ts := range l.ipFails {
		ts = pruneOlderThan(ts, now.Add(-l.PerIPWindow))
		if len(ts) == 0 {
			delete(l.ipFails, k)
		} else {
			l.ipFails[k] = ts
		}
	}
	for k, until := range l.emailLocked {
		if !until.After(now) {
			delete(l.emailLocked, k)
		}
	}
	for k, until := range l.ipLocked {
		if !until.After(now) {
			delete(l.ipLocked, k)
		}
	}
}

func emailIPKey(email, ip string) string {
	return email + "\x00" + ip
}

func pruneAndAppend(ts []time.Time, now time.Time, window time.Duration) []time.Time {
	cutoff := now.Add(-window)
	ts = pruneOlderThan(ts, cutoff)
	return append(ts, now)
}

func pruneOlderThan(ts []time.Time, cutoff time.Time) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}
