import { computed, type Ref } from 'vue';
import type { MediaFolder } from '../types/media';
export function useMediaFolders(
    folders: Ref<MediaFolder[]>,
    folder: Ref<number>,
    folderLabel: (item: MediaFolder) => string,
) {
    const currentFolder = computed(() => folders.value.find(({ id }) => id === folder.value));
    const children = computed(() => folders.value.filter(({ parent_id }) => parent_id === folder.value));
    const foldersByID = computed(() => new Map(folders.value.map((item) => [item.id, item])));
    function folderPath(id: number) {
        const path: MediaFolder[] = [];
        const visited = new Set<number>();
        let item = foldersByID.value.get(id);
        while (item && !visited.has(item.id)) {
            visited.add(item.id);
            path.unshift(item);
            item = item.parent_id === null ? undefined : foldersByID.value.get(item.parent_id);
        }
        return path;
    }
    const crumbs = computed(() => folderPath(folder.value));
    const folderOptions = computed(() =>
        folders.value.map((item) => {
            const path = folderPath(item.id);
            return { value: String(item.id), label: path.map(folderLabel).join(' / '), path };
        }),
    );
    const parentOptions = computed(() =>
        folderOptions.value.filter(({ path }) => !path.some(({ id }) => id === folder.value)),
    );
    return { currentFolder, children, crumbs, folderOptions, parentOptions };
}
