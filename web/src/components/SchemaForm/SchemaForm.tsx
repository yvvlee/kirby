import { createForm, onFormValuesChange, type Form } from '@formily/core'
import type { ISchema } from '@formily/json-schema'
import { createSchemaField, FormProvider } from '@formily/react'
import {
  ArrayCards,
  ArrayItems,
  DatePicker,
  FormItem,
  Input,
  NumberPicker,
  Select,
  Space,
  Switch,
  TimePicker,
} from '@formily/antd-v5'
import {
  type ComponentType,
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
} from 'react'

import {
  createWrappedSchema,
  normalizeData,
  unwrapValue,
  wrapValue,
  type EnumResource,
  type ModelResource,
  type SchemaNode,
} from '@/domain/schema'
import { t, useTranslation } from '@/i18n'

type FileFieldProps = {
  value?: string | string[]
  disabled?: boolean
  onChange?: (value: string | string[]) => void
  uploadType?: 'Image' | 'Video' | 'File'
  isArray?: boolean
}

export type SchemaFormHandle = {
  getValue: () => unknown
  setValue: (value: string) => void
  form: Form
}

export type SchemaFormProps = {
  config?: SchemaNode
  value?: string
  disabled?: boolean
  models?: ModelResource[]
  enums?: EnumResource[]
  fileUploadComponent?: ComponentType<FileFieldProps>
  onChange?: (value: unknown) => void
}

function MissingFileUpload(): never {
  throw new Error(t('文件字段需要通过 fileUploadComponent 显式注入上传组件'))
}

// Stable empty resources prevent language-only renders from reapplying saved values.
const emptyModels: ModelResource[] = []
const emptyEnums: EnumResource[] = []

const SchemaForm = forwardRef<SchemaFormHandle, SchemaFormProps>(
  function SchemaForm(
    {
      config,
      value = '',
      disabled = false,
      models = emptyModels,
      enums = emptyEnums,
      fileUploadComponent = MissingFileUpload,
      onChange,
    },
    ref,
  ) {
    const { locale } = useTranslation()
    const resources = useMemo(() => ({ models, enums }), [enums, models])
    const schema = useMemo(
      () => config ? createWrappedSchema(config, resources) : {},
      // createWrappedSchema reads the active locale through the shared translator.
      // eslint-disable-next-line react-hooks/exhaustive-deps
      [config, locale, resources],
    )
    const form = useMemo(() => createForm(), [])
    const configRef = useRef(config)
    const resourcesRef = useRef(resources)
    const onChangeRef = useRef(onChange)
    const suppressChangeRef = useRef(false)
    const debounceTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
    configRef.current = config
    resourcesRef.current = resources
    onChangeRef.current = onChange
    const SchemaField = useMemo(
      () => createSchemaField({
        components: {
          ArrayCards,
          ArrayItems,
          DatePicker,
          FileUpload: fileUploadComponent,
          FormItem,
          Input,
          NumberPicker,
          Select,
          Space,
          Switch,
          TimePicker,
        },
      }),
      [fileUploadComponent],
    )

    const setValue = useCallback((serializedValue: string) => {
      if (!config) return
      if (debounceTimerRef.current !== null) {
        clearTimeout(debounceTimerRef.current)
        debounceTimerRef.current = null
      }
      const normalized = normalizeData(config, serializedValue, resourcesRef.current)
      suppressChangeRef.current = true
      try {
        form.setValues(wrapValue(normalized, config.value), 'overwrite')
      } finally {
        suppressChangeRef.current = false
      }
    }, [config, form])

    useEffect(() => {
      const effectId = 'schema-form-values-change'
      form.addEffects(effectId, () => {
        onFormValuesChange(() => {
          if (suppressChangeRef.current || !configRef.current || !onChangeRef.current) return
          if (debounceTimerRef.current !== null) {
            clearTimeout(debounceTimerRef.current)
          }
          debounceTimerRef.current = setTimeout(() => {
            debounceTimerRef.current = null
            const activeConfig = configRef.current
            if (!activeConfig) return
            onChangeRef.current?.(unwrapValue(form.getFormState().values, activeConfig.value))
          }, 150)
        })
      })
      return () => {
        form.removeEffects(effectId)
        if (debounceTimerRef.current !== null) {
          clearTimeout(debounceTimerRef.current)
          debounceTimerRef.current = null
        }
      }
    }, [form])

    useEffect(() => {
      setValue(value)
    }, [setValue, value])

    useEffect(() => {
      form.setPattern(disabled ? 'disabled' : 'editable')
    }, [disabled, form])

    useImperativeHandle(ref, () => ({
      form,
      getValue: () => config
        ? unwrapValue(form.getFormState().values, config.value)
        : '',
      setValue,
    }), [config, form, setValue])

    if (!config) return null
    return (
      <FormProvider form={form}>
        <SchemaField schema={schema as ISchema} />
      </FormProvider>
    )
  },
)

export default SchemaForm
