import { Editor, Node } from '@tiptap/core';
import StarterKit from '@tiptap/starter-kit';

const visualTags = new Set([
    'p',
    'br',
    'h2',
    'h3',
    'h4',
    'h5',
    'strong',
    'b',
    'em',
    'i',
    'u',
    's',
    'ul',
    'ol',
    'li',
    'blockquote',
    'a',
    'hr',
]);
const mediaID = /^[1-9]\d{0,18}$/;

export function safeLink(value: string) {
    for (const char of value) {
        const code = char.charCodeAt(0);
        if (code < 33 || code === 127 || char === '\\' || /\s/.test(char)) return false;
    }
    if (/^(?:\/(?!\/)|#)/.test(value)) return true;
    if (!/^(?:https?:\/\/|mailto:|tel:)/i.test(value)) return false;
    try {
        const url = new URL(value);
        if (url.protocol === 'mailto:' || url.protocol === 'tel:') return url.pathname !== '';
        return (
            (url.protocol === 'https:' || url.protocol === 'http:') && !!url.hostname && !url.username && !url.password
        );
    } catch {
        return false;
    }
}

export function visualSource(value: string, pageImages: boolean) {
    if (/<!--|<!doctype|<\/?(?:html|head|body)\b/i.test(value)) return null;
    const template = document.createElement('template');
    template.innerHTML = value;
    for (const element of template.content.querySelectorAll('*')) {
        const tag = element.localName;
        if (element.namespaceURI !== 'http://www.w3.org/1999/xhtml') return null;
        if (tag === 'img' && pageImages && mediaID.test(element.getAttribute('data-media-id') ?? '')) {
            if ([...element.attributes].some(({ name }) => name !== 'data-media-id' && name !== 'alt')) return null;
            continue;
        }
        if (!visualTags.has(tag)) return null;
        for (const { name, value } of element.attributes) {
            if (tag !== 'a' || name !== 'href' || !safeLink(value)) return null;
        }
    }
    return template.innerHTML;
}

const ManagedImage = Node.create({
    name: 'managedImage',
    group: 'block',
    atom: true,
    addAttributes() {
        return {
            mediaId: {
                default: null,
                parseHTML: (element) => element.getAttribute('data-media-id'),
                renderHTML: ({ mediaId }) => ({ 'data-media-id': mediaId }),
            },
            alt: {
                default: '',
                parseHTML: (element) => element.getAttribute('alt') ?? '',
            },
        };
    },
    parseHTML() {
        return [
            {
                tag: 'img[data-media-id]',
                getAttrs: (element) => (mediaID.test(element.getAttribute('data-media-id') ?? '') ? null : false),
            },
        ];
    },
    renderHTML({ HTMLAttributes }) {
        return ['img', HTMLAttributes];
    },
    addNodeView() {
        return ({ node }) => {
            const dom = document.createElement('img');
            dom.alt = node.attrs.alt;
            dom.loading = 'lazy';
            const id = String(node.attrs.mediaId);
            if (mediaID.test(id)) dom.src = `/admin/media/files/${id}/preview`;
            return { dom };
        };
    },
});

export function createEditor(
    element: HTMLElement,
    pageImages: boolean,
    changed: (html: string) => void,
    selectionChanged: () => void,
    unsupportedPaste: () => void,
) {
    return new Editor({
        element,
        injectCSS: false,
        extensions: [
            StarterKit.configure({
                heading: { levels: [2, 3, 4, 5] },
                code: false,
                codeBlock: false,
                link: {
                    openOnClick: false,
                    autolink: false,
                    linkOnPaste: false,
                    isAllowedUri: safeLink,
                    HTMLAttributes: { target: null, rel: null, class: null },
                },
            }),
            ...(pageImages ? [ManagedImage] : []),
        ],
        editorProps: {
            handlePaste(_view, event) {
                if (!/<table\b/i.test(event.clipboardData?.getData('text/html') ?? '')) return false;
                event.preventDefault();
                unsupportedPaste();
                return true;
            },
        },
        onUpdate: ({ editor }) => changed(editor.isEmpty ? '' : editor.getHTML()),
        onTransaction: selectionChanged,
    });
}
