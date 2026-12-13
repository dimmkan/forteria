<template>
  <article class="preview" aria-labelledby="preview-title">
    <h1 id="preview-title">Основа визуальной системы</h1>
    <p>
      Development-only проверка tokens и primitives. Product navigation ещё не
      реализована.
    </p>

    <section class="preview-section" aria-labelledby="buttons-title">
      <h2 id="buttons-title">Кнопки</h2>
      <div class="preview-row">
        <BaseButton @click="store.recordInteraction"> Обычная </BaseButton>
        <BaseButton variant="confirm" @click="store.recordInteraction">
          Подтвердить
        </BaseButton>
        <BaseButton variant="danger" @click="store.recordInteraction">
          Удалить
        </BaseButton>
        <BaseButton disabled> Недоступно </BaseButton>
        <BaseButton loading> Сохранение </BaseButton>
      </div>
      <p aria-live="polite">
        Проверенных взаимодействий: {{ store.interactions }}
      </p>
    </section>

    <section class="preview-section" aria-labelledby="fields-title">
      <h2 id="fields-title">Поля</h2>
      <BaseInput
        id="preview-name"
        v-model="name"
        label="Название"
        placeholder="Введите название"
      />
      <BaseInput
        id="preview-error"
        v-model="invalidValue"
        label="С ошибкой"
        error="Введите корректное значение"
      />
      <BaseInput
        id="preview-disabled"
        model-value="Недоступное поле"
        label="Disabled"
        disabled
      />
    </section>

    <section class="preview-section" aria-labelledby="alerts-title">
      <h2 id="alerts-title">Сообщения</h2>
      <BaseAlert title="Информация">
        Светлая тема основана на Pajamas 140.0.2.
      </BaseAlert>
      <BaseAlert variant="success" title="Успех"> Tokens загружены. </BaseAlert>
      <BaseAlert variant="danger" title="Ошибка">
        Пример доступного error state.
      </BaseAlert>
    </section>

    <section class="preview-section" aria-labelledby="loading-title">
      <h2 id="loading-title">Загрузка</h2>
      <div class="preview-row">
        <BaseSpinner />
        <BaseSkeleton />
      </div>
    </section>
  </article>
</template>

<script setup lang="ts">
import { ref } from "vue";
import BaseAlert from "../components/BaseAlert.vue";
import BaseButton from "../components/BaseButton.vue";
import BaseInput from "../components/BaseInput.vue";
import BaseSkeleton from "../components/BaseSkeleton.vue";
import BaseSpinner from "../components/BaseSpinner.vue";
import { usePreviewStore } from "../stores/preview";

const store = usePreviewStore();
const name = ref("");
const invalidValue = ref("!");
</script>
