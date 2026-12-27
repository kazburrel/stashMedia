import { computed, onBeforeUnmount, ref } from 'vue';
import { usePage } from '@inertiajs/vue3';

type Settings = { enabled: boolean; siteKey: string };
type GoogleRecaptcha = {
    ready: (callback: () => void) => void;
    execute: (key: string, options: { action: string }) => Promise<string>;
};
declare global {
    interface Window {
        grecaptcha?: GoogleRecaptcha;
    }
}
let loading: Promise<GoogleRecaptcha> | undefined;

function loadGoogle(key: string): Promise<GoogleRecaptcha> {
    if (window.grecaptcha) return Promise.resolve(window.grecaptcha);
    if (!loading) {
        loading = new Promise<GoogleRecaptcha>((resolve, reject) => {
            const script = document.createElement('script');
            const timeout = window.setTimeout(() => fail(), 10000);
            function fail() {
                window.clearTimeout(timeout);
                script.remove();
                loading = undefined;
                reject(new Error('Verification could not load. Please try again.'));
            }
            script.src = `https://www.google.com/recaptcha/api.js?render=${encodeURIComponent(key)}`;
            script.async = true;
            script.onerror = fail;
            script.onload = () => {
                window.clearTimeout(timeout);
                if (window.grecaptcha) resolve(window.grecaptcha);
                else fail();
            };
            document.head.appendChild(script);
        });
    }
    return loading;
}

export function useRecaptcha() {
    let active = true;
    onBeforeUnmount(() => {
        active = false;
    });
    const page = usePage();
    const settings = computed(() => page.props.recaptcha as Settings | undefined);
    const enabled = computed(() => settings.value?.enabled === true);
    const verifying = ref(false);
    async function token(action: 'inspect' | 'process' | 'report') {
        if (!active) throw new Error('Submission cancelled.');
        if (!enabled.value) return '';
        if (!settings.value?.siteKey || verifying.value)
            throw new Error('Verification is temporarily unavailable. Please try again.');
        verifying.value = true;
        let timeout: number | undefined;
        try {
            const siteKey = settings.value.siteKey;
            const google = await loadGoogle(siteKey);
            if (!active) throw new Error('Submission cancelled.');
            const value = await new Promise<string>((resolve, reject) => {
                timeout = window.setTimeout(
                    () => reject(new Error('Verification timed out. Please try again.')),
                    10000,
                );
                google.ready(() => {
                    google
                        .execute(siteKey, { action })
                        .then((value) => {
                            if (value) resolve(value);
                            else reject(new Error('Verification failed. Please try again.'));
                        })
                        .catch(() => reject(new Error('Verification failed. Please try again.')));
                });
            });
            if (!active) throw new Error('Submission cancelled.');
            return value;
        } finally {
            window.clearTimeout(timeout);
            verifying.value = false;
        }
    }
    return { enabled, verifying, token };
}
