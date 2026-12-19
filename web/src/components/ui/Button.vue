<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from 'vue-router'

import { buttonBase, buttonLinkLayout, buttonLinkSizes, buttonSizes, buttonVariants } from './buttonStyles'

const props = withDefaults(defineProps<{
  variant?: keyof typeof buttonVariants
  size?: keyof typeof buttonSizes
  to?: RouteLocationRaw
  href?: string
}>(), {
  variant: 'outline',
  size: 'md',
})

</script>

<template>
  <component
    :is="props.to !== undefined ? RouterLink : props.href !== undefined ? 'a' : 'button'"
    v-bind="props.to !== undefined ? { to: props.to } : props.href !== undefined ? { href: props.href } : {}"
    :class="[
      buttonBase,
      buttonVariants[props.variant],
      props.to !== undefined || props.href !== undefined
        ? [buttonLinkLayout, buttonLinkSizes[props.size]]
        : ['whitespace-nowrap', buttonSizes[props.size]],
    ]"
  >
    <slot />
  </component>
</template>
