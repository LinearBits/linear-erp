import { PenToolIcon } from 'lucide-react';
import '../frame/base';
import { EditorPage } from '../components/editor/EditorPage';
import { navigateTo } from '../components/app/appNavigation';
import { StudioFrame } from '../frame/StudioFrame';
import { useProjectStore } from '../store/projectStore';

export default function PriceTagEditorPage() {
  const projectName = useProjectStore((state) => state.meta.name);
  return (
    <StudioFrame page="editor" icon={PenToolIcon} description={projectName || undefined}>
      {(banner) => (
        <EditorPage
          banner={banner}
          onOpenTemplates={() => navigateTo('templates')}
          onGoHome={() => navigateTo('home')}
        />
      )}
    </StudioFrame>
  );
}
