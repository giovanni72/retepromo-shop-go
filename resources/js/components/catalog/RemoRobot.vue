<script setup lang="ts">
import { useId } from 'vue';
const uid = useId();
</script>
<template>
    <svg class="bot" aria-hidden="true" viewBox="0 0 240 235">
        <defs>
            <radialGradient :id="uid + '-shell'" cx=".35" cy=".2" r=".83">
                <stop stop-color="#fff" />
                <stop offset=".54" stop-color="#f8ffff" />
                <stop offset=".79" stop-color="#c5dbdf" />
                <stop offset=".93" stop-color="#89a5af" />
                <stop offset="1" stop-color="#e4ffff" />
            </radialGradient>
            <linearGradient :id="uid + '-face'" x2=".28" y2="1">
                <stop stop-color="#32636c" />
                <stop offset=".52" stop-color="#0a222f" />
                <stop offset=".91" stop-color="#071724" />
                <stop offset="1" stop-color="#133a46" />
            </linearGradient>
            <linearGradient :id="uid + '-mint'" x2=".6" y2="1">
                <stop stop-color="#90ffe2" />
                <stop offset=".48" stop-color="#24c4a4" />
                <stop offset="1" stop-color="#006f6e" />
            </linearGradient>
            <radialGradient :id="uid + '-orange'" cx=".35" cy=".22" r=".82">
                <stop stop-color="#ffe2a9" />
                <stop offset=".4" stop-color="#ff9957" />
                <stop offset="1" stop-color="#d64420" />
            </radialGradient>
        </defs>
        <g :fill="'url(#' + uid + '-shell)'">
            <ellipse cx="93" cy="210" rx="19" ry="13" transform="rotate(10 93 210)" />
            <ellipse cx="143" cy="210" rx="19" ry="13" transform="rotate(-14 143 210)" />
            <path d="M75 143Q118 126 158 145C180 174 156 211 121 213C76 213 57 175 75 143Z" />
            <path d="M73 151Q44 145 38 183C36 205 58 207 65 187Z" />
            <g class="wave">
                <path d="M157 151Q180 140 192 127L209 145Q191 181 163 174Z" />
                <rect
                    x="181"
                    y="130"
                    width="32"
                    height="16"
                    rx="8"
                    :fill="'url(#' + uid + '-mint)'"
                    transform="rotate(28 197 138)"
                />
                <path
                    d="M190 132C181 126 177 109 183 107Q190 104 194 114L202 94Q209 83 215 93L214 101Q225 92 227 103L224 112Q234 110 230 122L219 140Q208 150 190 132Z"
                />
            </g>
            <circle cx="116" cy="181" r="13" :fill="'url(#' + uid + '-mint)'" />
            <path fill="white" d="M116 171Q117 180 126 181Q117 182 116 191Q115 182 106 181Q115 180 116 171" />
            <g class="head">
                <path d="M115 48Q114 25 131 18" stroke="#698995" stroke-width="6" fill="none" />
                <circle cx="132" cy="16" r="12" :fill="'url(#' + uid + '-orange)'" />
                <rect x="21" y="77" width="192" height="48" rx="20" :fill="'url(#' + uid + '-mint)'" />
                <path
                    d="M34 95C34 50 62 35 116 35S198 50 198 95C198 142 175 157 116 157S34 142 34 95Z"
                    stroke="#b4c9cf"
                    stroke-width="1"
                />
                <path
                    d="M49 99Q49 59 115 59Q182 59 182 99Q182 140 115 140Q49 140 49 99Z"
                    :fill="'url(#' + uid + '-face)'"
                    stroke="#819ba4"
                    stroke-width="3"
                />
                <path
                    d="M62 88Q76 63 126 68"
                    fill="none"
                    stroke="white"
                    stroke-width="5"
                    stroke-linecap="round"
                    opacity=".16"
                />
                <g fill="#78ffe2" class="blink" style="filter: drop-shadow(0 0 5px #3cfeda)">
                    <rect x="81" y="84" width="13" height="25" rx="7" />
                    <rect x="137" y="84" width="13" height="25" rx="7" />
                </g>
                <g fill="none" stroke="#86ffe6" stroke-width="5" stroke-linecap="round">
                    <path class="joy" d="M77 98q10-19 20 0m35 0q10-19 20 0" />
                    <path d="M105 112q10 12 21 0" />
                </g>
                <g fill="#ff956e">
                    <ellipse cx="74" cy="112" rx="7" ry="3" />
                    <ellipse cx="157" cy="112" rx="7" ry="3" />
                </g>
            </g>
        </g>
    </svg>
</template>
<style scoped>
.bot {
    width: 130px;
    overflow: visible;
    display: block;
    filter: drop-shadow(0 11px 9px #0e4b5023);
    animation: float 4s ease-in-out infinite;
}
.wave,
.blink,
.head {
    transform-box: fill-box;
    transform-origin: center;
}
.wave {
    transform-origin: 20% 85%;
    animation: wave 5s ease-in-out infinite;
}
.blink {
    animation: blink 4.7s infinite;
}
.head {
    animation: tilt 7s infinite;
}
.thinking .head {
    animation: tilt 1s infinite;
}
.happy .blink {
    display: none;
}
.joy {
    display: none;
}
.happy .joy {
    display: block;
}
@keyframes float {
    50% {
        transform: translateY(-7px);
    }
}
@keyframes blink {
    0%,
    44%,
    49%,
    100% {
        transform: scaleY(1);
    }
    46% {
        transform: scaleY(0.04);
    }
}
@keyframes wave {
    10%,
    20% {
        transform: rotate(17deg);
    }
    5%,
    15%,
    25%,
    100% {
        transform: rotate(-9deg);
    }
}
@keyframes tilt {
    0%,
    45%,
    100% {
        transform: rotate(-4deg);
    }
    55%,
    87% {
        transform: rotate(3deg);
    }
}
@media (prefers-reduced-motion: reduce) {
    .bot,
    .bot * {
        animation: none !important;
    }
}
</style>
