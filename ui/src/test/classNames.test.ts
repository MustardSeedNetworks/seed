import { resolve } from 'node:path';
import { describeClassNames } from '@mustardseednetworks/ui-shared/test/classNames';

describeClassNames({ root: resolve(import.meta.dirname, '../..') });
