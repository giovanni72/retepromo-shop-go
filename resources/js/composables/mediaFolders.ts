import { computed, type Ref } from 'vue';
import type { MediaFolder } from '../types/media';
export function useMediaFolders(
    folders: Ref<MediaFolder[]>,
    folder: Ref<number>,
    folderLabel: (item: MediaFolder) => string,
) {
    const currentFolder = computed(() => folders.value.find(({ id }) => id === folder.value));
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
    return { currentFolder, crumbs, folderOptions, parentOptions };
}

export function folderRows(
    folders: MediaFolder[],
    expanded: Set<number>,
    search: string,
    label: (folder: MediaFolder) => string,
) {
    const children = new Map<number | null, MediaFolder[]>();
    for (const folder of folders) {
        const siblings = children.get(folder.parent_id) ?? [];
        siblings.push(folder);
        children.set(folder.parent_id, siblings);
    }

    const query = search.trim().toLowerCase();
    type Row = { id: number; name: string; depth: number; branch: boolean; open: boolean };
    const rows: Row[] = [];
    function visit(parent: number | null, depth: number) {
        for (const folder of children.get(parent) ?? []) {
            const id = folder.id;
            const name = label(folder);
            const branch = children.has(id);
            const open = branch && (!!query || expanded.has(id));
            const position = rows.length;
            rows.push({ id, name, depth, branch, open });
            if (open) visit(id, depth + 1);
            if (query && rows.length === position + 1 && !name.toLowerCase().includes(query)) rows.pop();
        }
    }
    visit(null, 0);
    return rows;
}
