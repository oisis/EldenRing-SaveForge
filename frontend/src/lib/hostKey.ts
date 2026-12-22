export interface HostKeyChange {
    known: string;
    presented: string;
    // The new key in authorized_keys format, as SaveDeployTarget expects it.
    key: string;
}

// Reads the error of backend/deploy/hostkey.go hostKeyChangedError. The marker
// counts only at the start: other errors can quote text sent by the server, which
// could forge the fingerprints shown to the user.
export function parseHostKeyChange(error: unknown): HostKeyChange | null {
    const m = /^(?:(?:upload|launch) failed: )?\[host-key-changed\] .*\(known (SHA256:\S+), now (SHA256:\S+), key (\S+ \S+)\)/.exec(String(error));
    return m && {known: m[1], presented: m[2], key: m[3]};
}
