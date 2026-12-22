import {describe, it, expect, vi, beforeEach} from 'vitest';
import {render, screen, fireEvent, waitFor} from '@testing-library/react';

const api = vi.hoisted(() => ({
    GetDeployTargets: vi.fn(), SaveDeployTarget: vi.fn(), TestSSHConnection: vi.fn(), ListSaveBackups: vi.fn(),
    DeployAndLaunch: vi.fn(),
}));
vi.mock('../../wailsjs/go/main/App', () => {
    const names = ['GetSteamIDString', 'SetSteamIDFromString', 'DeleteDeployTarget', 'DeploySave', 'DownloadRemoteSave',
        'LaunchRemoteGame', 'CloseRemoteGame', 'CloseAndDownload', 'PrepareConversion', 'ExecuteConversion',
        'BackupCurrentSave', 'DiagnosticRecoveryStatus', 'ExportDiagnosticLog', 'SetActiveBackup', 'UnsetActiveBackup',
        'DeleteSaveBackup', 'CreateManualBackup', 'UpdateBackupMeta', 'DownloadBackupFile', 'LoadSaveFromPath'];
    return {...Object.fromEntries(names.map(n => [n, vi.fn().mockResolvedValue('')])), ...api};
});
vi.mock('../lib/repairIssues', () => ({scanRepairIssuesLoaded: vi.fn()}));
vi.mock('../lib/toast', () => ({default: {success: vi.fn(), error: vi.fn(), loading: vi.fn(() => 'id')}}));
vi.mock('./FavoritesManager', () => ({FavoritesManager: () => null}));
vi.mock('../state/favorites', () => ({useFavorites: () => ({favorites: new Set(), count: 0})}));
vi.mock('./InventoryIssuesModal', () => ({InventoryIssuesModal: () => null}));
vi.stubGlobal('localStorage', {getItem: () => null, setItem: () => {}, removeItem: () => {}});

import {SettingsTab} from './SettingsTab';
import toast from '../lib/toast';

const KEY = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample+/=';
const CHANGED = `[host-key-changed] 192.0.2.7:22 does not have the host key it had before (known SHA256:oldOLD+/1, now SHA256:newNEW+/2, key ${KEY})`;
const deck = {type: 'ssh', name: 'Deck', host: '192.0.2.7', port: 22, user: 'deck', keyPath: '~/k', savePath: '/s', gameStartCmd: '', gameStopCmd: '', hostKey: 'ssh-ed25519 OLD'};

async function renderTab() {
    render(<SettingsTab theme="dark" setTheme={vi.fn()} columnVisibility={{id: false, category: false}} setColumnVisibility={vi.fn()}
        safetyProfile="safe" debugMode={false} setDebugMode={vi.fn()} platform="PS4" saveLoadKey={0}
        selectedDeployTarget="Deck" setSelectedDeployTarget={vi.fn()} onAfterLoad={vi.fn()} charIndex={0} onComplete={vi.fn()} />);
    await screen.findByText('Deck (192.0.2.7)');
}

describe('SettingsTab SSH host key', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        api.GetDeployTargets.mockResolvedValue([deck]);
        api.SaveDeployTarget.mockResolvedValue(undefined);
    });

    it('shows both fingerprints and saves the new key only after confirmation', async () => {
        api.TestSSHConnection.mockRejectedValue(CHANGED);
        await renderTab();
        fireEvent.click(screen.getByText('Test'));
        const dialog = await screen.findByRole('dialog', {name: 'SSH host key changed'});
        expect(dialog.textContent).toContain('SHA256:oldOLD+/1');
        expect(dialog.textContent).toContain('SHA256:newNEW+/2');
        expect(api.SaveDeployTarget).not.toHaveBeenCalled();

        fireEvent.click(screen.getByText('Trust new key'));
        await waitFor(() => expect(api.SaveDeployTarget).toHaveBeenCalledTimes(1));
        expect(api.SaveDeployTarget.mock.calls[0][0]).toMatchObject({name: 'Deck', host: '192.0.2.7', hostKey: KEY});
        await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    });

    it('cancel keeps the remembered key', async () => {
        api.TestSSHConnection.mockRejectedValue(CHANGED);
        await renderTab();
        fireEvent.click(screen.getByText('Test'));
        await screen.findByRole('dialog');
        fireEvent.click(screen.getByText('Cancel'));
        await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
        expect(api.SaveDeployTarget).not.toHaveBeenCalled();
    });

    it('other connection errors open no dialog', async () => {
        api.TestSSHConnection.mockRejectedValue('[tcp-dial] cannot reach 192.0.2.7:22');
        await renderTab();
        fireEvent.click(screen.getByText('Test'));
        await waitFor(() => expect(api.TestSSHConnection).toHaveBeenCalled());
        expect(screen.queryByRole('dialog')).toBeNull();
    });

    // Before it proves any key, a server can send its own text, which ends up in the error.
    it('ignores the marker inside text sent by the server', async () => {
        api.TestSSHConnection.mockRejectedValue(`[ssh-handshake] SSH handshake/authentication to 192.0.2.7:22 as "deck" failed: ssh: disconnect, reason 2: ${CHANGED}`);
        await renderTab();
        fireEvent.click(screen.getByText('Test'));
        await waitFor(() => expect(toast.error).toHaveBeenCalled());
        expect(screen.queryByRole('dialog')).toBeNull();
    });

    it.each(['upload', 'launch'])('recognizes the error of a failed %s step', async step => {
        api.DeployAndLaunch.mockRejectedValue(`${step} failed: ${CHANGED}`);
        await renderTab();
        fireEvent.click(screen.getByText('Deploy & Launch'));
        await screen.findByRole('dialog');
    });

    it('the edit form leaves the remembered key to the backend', async () => {
        await renderTab();
        fireEvent.click(screen.getByText('Edit'));
        fireEvent.click(screen.getByText('Save'));
        await waitFor(() => expect(api.SaveDeployTarget).toHaveBeenCalledTimes(1));
        expect(api.SaveDeployTarget.mock.calls[0][0]).toMatchObject({name: 'Deck', hostKey: ''});
    });

    it('Save Manager errors open the dialog, and trusting reloads its list', async () => {
        api.ListSaveBackups.mockRejectedValueOnce(CHANGED).mockResolvedValue([]);
        await renderTab();
        fireEvent.click(screen.getByText('Save Manager'));
        await screen.findByRole('dialog');
        fireEvent.click(screen.getByText('Trust new key'));
        await waitFor(() => expect(api.ListSaveBackups).toHaveBeenCalledTimes(2));
    });
});
