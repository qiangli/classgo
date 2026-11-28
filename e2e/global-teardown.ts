import path from 'path';
import { rmSync } from 'fs';
import { stopServer } from './helpers/server.js';

async function globalTeardown() {
  console.log('Stopping test server...');
  stopServer();
  console.log('Server stopped.');
  // The admin session file holds a live session cookie; do not leave it behind.
  rmSync(path.join(__dirname, '.auth', 'admin-state.json'), { force: true });
}

export default globalTeardown;
