import { FileText } from 'lucide-react';
import './FileDropOverlay.css';
import { copy } from '../config/copy';

interface FileDropOverlayProps {
  visible: boolean;
}

export default function FileDropOverlay({ visible }: FileDropOverlayProps): JSX.Element | null {
  if (!visible) return null;

  return (
    <div className="file-drop-overlay" role="status" aria-live="polite" aria-label={copy('file.drop.zone.active')}>
      <div className="file-drop-overlay-content">
        <div className="file-drop-overlay-icon">
          <FileText size={48} />
        </div>
        <div className="file-drop-overlay-text">{copy('drop.files.to.open')}</div>
      </div>
    </div>
  );
}
